// Package deliver 回调投递管线（td_v3 §7.2 / §9.3-9.5）
//
// 消费解耦：Kafka handler 只建行（callback_no 唯一键幂等）→ 立即起首投 goroutine，
// HTTP 不在消费路径上（消费吞吐 = DB insert，与商家端点快慢无关）。
//
// 首投与 Tick 派发共用同一套准入（限流闸 → 商家信号量/溢出闸 → CAS 认领），两入口不重复投递：
//   - 准入闸（gate.go，hook.md 方案）：令牌桶限流 → 商家并发信号量（硬上限）→ 全局共享池；
//     商家满走溢出（水位 + 单商家溢出上限 + 溢出商家数上限，Pass1 常规轮 → Pass2 溢出轮）
//   - 限流/信号量/溢出拒绝 = 本服务容量或商家限速 → 调度退避（OffloadDelay±jitter，
//     不计 attempt，不烧商家退避表）
//   - HTTP 失败 = 商家端点问题 → 失败退避（attempt+1，间隔表），耗尽 → DEAD
//   - 端点死亡 → 商家熔断（breaker 包）：行睡到 openUntil，恢复后补投（不丢通知）
//
// 商家级限流/信号量/熔断参数存 merchant_tab cb_* 列（deploy/sql/005），cfgCache 节流
// 异步刷新热生效（0 = yaml 默认；负数熔断阈值 = 禁用该商家熔断）。
//
// 重试/兜底：Tick 扫 next_retry_at <= now（下界截断的行内闹钟，无时间范围），
// 被扫出的行本轮必然离开窗口（投出/调度退避/熔断沉睡/终态），无滞留堆积；
// 崩溃恢复走 DELIVERING 孤儿行（staleness 阈值，多实例安全）。
package deliver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	coinhmac "coin-pay/common/hmac"
	"coin-pay/common/mq"
	"coin-pay/service/callback_svr/internal/breaker"
	"coin-pay/service/callback_svr/internal/deps"
	"coin-pay/service/callback_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

const eventTypeConfirmed = "PAYMENT_CONFIRMED"

// scanBatchLimit 单轮 Tick 扫描批次上限（配合每商家配额窗口使用）
const scanBatchLimit = 50

// EventPayload payment.confirmed 的业务负载
type EventPayload struct {
	PayID       string `json:"pay_id"`
	TxHash      string `json:"tx_hash"`
	Amount      string `json:"amount"`
	ChainID     int64  `json:"chain_id"`
	Token       string `json:"token"`
	Late        bool   `json:"late"`
	ConfirmedAt string `json:"confirmed_at"`
}

type Deliverer struct {
	Svc  *svc.ServiceContext // 仅 Config（准入默认值/退避参数）
	DepS *deps.Deps          // Broker/HTTPClient/Query/Box
	gate *Gate               // 限流 + 商家信号量 + 全局池 + 溢出
	brk  *breaker.Registry   // 商家熔断
	cfg  *cfgCache           // 商家级参数（merchant_tab cb_* 列缓存）
	def  MerchantLimits      // yaml 默认限额（DB 未覆盖时用）
}

func New(s *svc.ServiceContext, dep *deps.Deps) *Deliverer {
	def := MerchantLimits{
		RateLimit:       s.Config.MerchantRateLimit,
		RateBurst:       s.Config.MerchantRateBurst,
		MaxConc:         s.Config.MerchantMaxConcurrency,
		MaxOverflow:     s.Config.MerchantMaxOverflow,
		BrkThreshold:    s.Config.BreakerFailThreshold,
		BrkBasePauseSec: s.Config.BreakerBasePauseSec,
		BrkMaxPauseSec:  s.Config.BreakerMaxPauseSec,
	}
	d := &Deliverer{
		Svc:  s,
		DepS: dep,
		gate: NewGate(s.Config.DeliverConcurrency, OverflowPolicy{
			Enable:         s.Config.OverflowEnable,
			HighWater:      s.Config.OverflowHighWater,
			MaxMerchants:   s.Config.MaxOverflowMerchants,
			DefPerMerchant: s.Config.MerchantMaxOverflow,
		}),
		brk: breaker.NewRegistry(brkCfg(def)),
		cfg: newCfgCache(loadMerchantCfgLoader(dep.Query), cfgRefreshTTL(s.Config.MerchantCfgRefreshSec)),
		def: def,
	}
	// 启动同步首载商家配置（失败不阻塞启动，后台刷新兜底）
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := d.cfg.refreshNow(ctx); err != nil {
		logx.Errorf("merchant cfg initial load: %v（先用 yaml 默认值，后台刷新兜底）", err)
	} else {
		logx.Infof("merchant cfg loaded: %d merchants", d.cfg.snapshotSize())
	}
	return d
}

func cfgRefreshTTL(sec int64) time.Duration {
	if sec <= 0 {
		sec = 30
	}
	return time.Duration(sec) * time.Second
}

// brkCfg MerchantLimits → breaker.Config
func brkCfg(l MerchantLimits) breaker.Config {
	return breaker.Config{
		FailThreshold: l.BrkThreshold,
		BasePause:     time.Duration(l.BrkBasePauseSec) * time.Second,
		MaxPause:      time.Duration(l.BrkMaxPauseSec) * time.Second,
	}
}

// limitsFor 商家限额解析：DB cb_* 覆盖 yaml 默认（0 = 用默认；负数熔断阈值 = 禁用熔断）。
// 附带节流触发 DB 刷新（hot reload）。
func (d *Deliverer) limitsFor(mid int64) MerchantLimits {
	lim := d.def
	raw := d.cfg.Get(mid)
	if raw.RateLimit > 0 {
		lim.RateLimit = raw.RateLimit
	}
	if raw.RateBurst > 0 {
		lim.RateBurst = int(raw.RateBurst)
	}
	if raw.MaxConc > 0 {
		lim.MaxConc = int(raw.MaxConc)
	}
	if raw.MaxOverflow > 0 {
		lim.MaxOverflow = int64(raw.MaxOverflow)
	}
	if raw.BrkThreshold != 0 {
		if raw.BrkThreshold < 0 {
			lim.BrkThreshold = 0 // 负数 = 永不跳闸（禁用熔断）
		} else {
			lim.BrkThreshold = int(raw.BrkThreshold)
		}
	}
	if raw.BrkBasePauseSec > 0 {
		lim.BrkBasePauseSec = int64(raw.BrkBasePauseSec)
	}
	if raw.BrkMaxPauseSec > 0 {
		lim.BrkMaxPauseSec = int64(raw.BrkMaxPauseSec)
	}
	return lim
}

// HandleEvent Kafka 消费入口（payment.confirmed）
func (d *Deliverer) HandleEvent(ctx context.Context, evt mq.Event) error {
	var pl EventPayload
	if err := evt.DecodePayload(&pl); err != nil {
		return err // 反序列化失败 = 毒消息，上层会 commit 跳过
	}
	if pl.PayID == "" {
		return errors.New("payload.pay_id required")
	}
	return d.processConfirmed(ctx, pl)
}

// ResetStaleDelivering 启动恢复：崩溃遗留在 DELIVERING 的孤儿行放回 FAILED（Tick 续投）。
// staleness 阈值（>HTTP 超时）内的"新鲜" DELIVERING 行不动 —— 多实例部署时不抢
// 其他实例正在投的行；单实例重启自家孤儿最多多等一个阈值，换多实例安全（td_v3 §9.7）。
// attempt_count 不变，重试预算不受影响。
func (d *Deliverer) ResetStaleDelivering(ctx context.Context) (int64, error) {
	now := time.Now()
	stale := now.Add(-time.Duration(d.Svc.Config.DeliverStalenessSec) * time.Second)
	res, err := d.DepS.Query.CallbackLogTab.WithContext(ctx).
		Where(d.DepS.Query.CallbackLogTab.Status.Eq(consts.CallbackDelivering)).
		Where(d.DepS.Query.CallbackLogTab.UpdatedAt.Lt(stale)).
		Updates(map[string]interface{}{
			"status":        consts.CallbackFailed,
			"next_retry_at": now,
			"updated_at":    now,
		})
	return res.RowsAffected, err
}

// Tick 重试/兜底派发（ticker 定时驱动，启动恢复也走这里）：
// 到期扫描 → 终态/熔断过滤 → Pass1 常规轮 → Pass2 溢出轮 → 拒绝行调度退避。
func (d *Deliverer) Tick(ctx context.Context) (int, error) {
	rows, err := d.scanDue(ctx)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	// D3 终态跳过：订单已 CLOSED/CANCELED（状态机无出边）→ 行直接 DEAD
	alive := make([]*model.CallbackLogTab, 0, len(rows))
	for i := range rows {
		if d.skipTerminal(ctx, &rows[i]) {
			continue
		}
		alive = append(alive, &rows[i])
	}

	// 商家熔断参数热应用（DB cb_breaker_* → Registry，本批出现的商家逐个换参）
	d.configureBreakers(alive)

	// 熔断闸：跳闸中的商家整批睡到各自 openUntil（离开扫描窗口，恢复后补投）
	ready := make([]*model.CallbackLogTab, 0, len(alive))
	sleeping := make(map[int64][]*model.CallbackLogTab) // merchantID → 行
	for _, row := range alive {
		if d.brk.Allow(row.MerchantID) {
			ready = append(ready, row)
			continue
		}
		sleeping[row.MerchantID] = append(sleeping[row.MerchantID], row)
	}
	for mid, rows := range sleeping {
		d.pushRowsTo(ctx, rows, d.brk.OpenUntil(mid))
	}

	// 两轮派发：Pass1 常规通路（商家信号量 + 全局票，信号量是并发硬上限），
	// Pass1 没过（信号量满/全局满）的行转入 Pass2 溢出通路（水位+额度受控借用）
	n1, missed1 := d.dispatchPass(ctx, ready, passNormal)
	n2, missed2 := d.dispatchPass(ctx, missed1, passOverflow)
	d.offloadRows(ctx, missed2) // 满载：调度退避，不计失败
	return n1 + n2, nil
}

// configureBreakers 本批出现的商家逐个热应用熔断参数（DB 覆盖值；去重避免重复换参）
func (d *Deliverer) configureBreakers(rows []*model.CallbackLogTab) {
	seen := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.MerchantID]; ok {
			continue
		}
		seen[row.MerchantID] = struct{}{}
		d.brk.Configure(row.MerchantID, brkCfg(d.limitsFor(row.MerchantID)))
	}
}

// processConfirmed 幂等建行（callback_no 唯一键）。只 insert，不投递：
// 新行 → 起首投 goroutine（异步，不在消费路径上）；行已存在 → 重试节奏归 Tick。
func (d *Deliverer) processConfirmed(ctx context.Context, pl EventPayload) error {
	q := d.DepS.Query
	p, err := q.PaymentsTab.WithContext(ctx).
		Where(q.PaymentsTab.PayID.Eq(pl.PayID)).First()
	if err != nil {
		return fmt.Errorf("load payment %s: %w", pl.PayID, err) // 事件先于订单可见（理论不可能），重投兜底
	}
	m, err := q.MerchantTab.WithContext(ctx).
		Where(q.MerchantTab.ID.Eq(p.MerchantID)).First()
	if err != nil {
		return fmt.Errorf("load merchant %d: %w", p.MerchantID, err)
	}

	body, err := json.Marshal(map[string]any{
		"event_type":        eventTypeConfirmed,
		"pay_id":            p.PayID,
		"merchant_order_no": p.MerchantOrderNo,
		"chain_id":          p.ChainID,
		"token":             p.TokenAddr,
		"amount":            p.PaidAmount,
		"tx_hash":           derefStr(p.TxHash),
		"late":              p.LateFlag == 1,
		"confirmed_at":      fmtTimePtr(p.ConfirmedAt),
	})
	if err != nil {
		return err
	}
	no := fmt.Sprintf("%s:%s", p.PayID, eventTypeConfirmed)

	// 幂等行：callback_no 单字段唯一（td_v3 §5.13）
	row, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.CallbackNo.Eq(no)).First()
	switch {
	case err == nil:
		// 行已存在（事件重复消费/重启重放）一律不再立即投递：
		//   终态（SUCCESS/DEAD）→ 无事可做；非终态 → 重试节奏归 Tick 按 next_retry_at 调度，
		//   防止绕过退避/熔断反复打商家端点（D3）
		return nil
	case gorm.ErrRecordNotFound == err:
		row = &model.CallbackLogTab{
			CallbackNo: no,
			PayID:      p.PayID,
			MerchantID: p.MerchantID,
			EventType:  eventTypeConfirmed,
			Payload:    string(body),
			TargetURL:  m.CallbackURL,
			Status:     consts.CallbackPending,
		}
		if err := q.CallbackLogTab.WithContext(ctx).Create(row); err != nil {
			if strings.Contains(err.Error(), "duplicate key") {
				return nil // 并发下别的 worker 已建行并处理
			}
			return err
		}
	default:
		return err
	}

	// 首投异步：ctx 随进程取消，未竟投递由 ResetStaleDelivering 兜底（at-least-once）
	go d.firstAttempt(ctx, row)
	return nil
}

// firstAttempt 新行立即投递（异步）。与 Tick 同一套准入：
// 熔断闸 → 常规通路（商家信号量+全局）→ 溢出通路 → 全拒走调度退避。
func (d *Deliverer) firstAttempt(ctx context.Context, row *model.CallbackLogTab) {
	// 商家熔断参数热应用（首投路径同样吃 DB 配置）
	d.brk.Configure(row.MerchantID, brkCfg(d.limitsFor(row.MerchantID)))
	if !d.brk.Allow(row.MerchantID) {
		d.pushRowsTo(ctx, []*model.CallbackLogTab{row}, d.brk.OpenUntil(row.MerchantID))
		return
	}
	switch d.trySpawn(ctx, row, passNormal) {
	case spawnSpawned, spawnLostRace:
		return
	case spawnRateLimited:
		d.offloadRows(ctx, []*model.CallbackLogTab{row})
		return
	}
	switch d.trySpawn(ctx, row, passOverflow) {
	case spawnSpawned, spawnLostRace:
		return
	}
	d.offloadRows(ctx, []*model.CallbackLogTab{row}) // 满载：调度退避，不计失败
}

type spawnResult int

const (
	spawnSpawned     spawnResult = iota // 已认领并起投递 goroutine
	spawnLostRace                       // CAS 失败：行已被其他 worker 认领
	spawnNoTicket                       // 信号量/全局池/溢出额度满：本轮没排上
	spawnRateLimited                    // 令牌桶拒绝：本轮没排上（与满载同口径调度退避）
)

// dispatchPass 派发通路：passNormal = 商家信号量+全局（常规），
// passOverflow = 溢出（水位/单商家额度/溢出商家数上限约束下的全局借用）
type dispatchPass int

const (
	passNormal   dispatchPass = iota
	passOverflow
)

// trySpawn 认领 + 起投递 goroutine（限流闸 → 准入通路 → CAS 认领）。
// 全部非阻塞 Try：拿不到立即返回，行留 DB（PENDING）走调度退避，内存不排队。
func (d *Deliverer) trySpawn(ctx context.Context, row *model.CallbackLogTab, pass dispatchPass) spawnResult {
	lim := d.limitsFor(row.MerchantID)
	// 限流闸：商家 req/s 超速直接拒绝（令牌已随本次检查消费，与 hook.md 一致）
	if !d.gate.AllowRate(row.MerchantID, lim) {
		return spawnRateLimited
	}
	var rel func()
	var ok bool
	if pass == passNormal {
		rel, ok = d.gate.TryNormal(row.MerchantID, lim) // 商家信号量 + 全局票
	} else {
		rel, ok = d.gate.TryOverflow(row.MerchantID, lim) // 溢出：受控借全局
	}
	if !ok {
		return spawnNoTicket
	}
	if !d.claim(ctx, row) {
		rel()
		return spawnLostRace
	}
	go d.post(ctx, row, rel)
	return spawnSpawned
}

// claim CAS 占用：仅 PENDING/FAILED 可进入 DELIVERING（防 consumer/首投/Tick 三方重复投递）
func (d *Deliverer) claim(ctx context.Context, row *model.CallbackLogTab) bool {
	res, err := d.DepS.Query.CallbackLogTab.WithContext(ctx).
		Where(d.DepS.Query.CallbackLogTab.ID.Eq(row.ID),
			d.DepS.Query.CallbackLogTab.Status.In(consts.CallbackPending, consts.CallbackFailed)).
		Updates(map[string]interface{}{"status": consts.CallbackDelivering, "updated_at": time.Now()})
	return err == nil && res.RowsAffected == 1
}

// post 单次投递：HMAC 签名 POST → 分类回写。票在 defer 统一归还。
// 熔断记账：2xx 清零闭合；超时/5xx/429 计数（连续达阈值跳闸）；4xx(非429) 不计
// （端点活着、集成坏了，行级 DEAD 已处理，不应误伤联调中的商家）。
func (d *Deliverer) post(ctx context.Context, row *model.CallbackLogTab, release func()) {
	defer release()
	q := d.DepS.Query

	m, err := q.MerchantTab.WithContext(ctx).Where(q.MerchantTab.ID.Eq(row.MerchantID)).First()
	if err != nil {
		d.finish(ctx, row, 0, "load merchant: "+err.Error())
		return
	}
	if m.CallbackDisabled {
		// 运营关停：直接 DEAD（补拉走运营流程），不再烧退避表也不进熔断计数
		_ = d.dead(ctx, row, 0, "merchant callback disabled (ops)")
		return
	}

	// api_secret_enc → AES-256-GCM 解密后作 HMAC key（历史明文行 Decrypt 原样返回兼容）
	sec, derr := d.DepS.Box.Decrypt(m.APISecretEnc)
	if derr != nil {
		d.finish(ctx, row, 0, "decrypt api secret: "+derr.Error())
		return
	}
	ts := fmt.Sprintf("%d", time.Now().Unix())
	stringToSign := coinhmac.BuildOutgoingStringToSign(ts, []byte(row.Payload))
	sig := coinhmac.SignString(sec, stringToSign)

	req, rErr := http.NewRequest(http.MethodPost, row.TargetURL, bytes.NewReader([]byte(row.Payload)))
	if rErr != nil {
		d.finish(ctx, row, 0, "build request: "+rErr.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Event-Id", row.CallbackNo)
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", sig)

	resp, perr := d.DepS.HTTPClient.Do(req)
	code := 0
	if perr == nil {
		code = resp.StatusCode
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}

	if perr == nil && code >= 200 && code < 300 {
		d.brk.Success(row.MerchantID)
		d.finish(ctx, row, code, "")
		return
	}

	lastErr := ""
	if perr != nil {
		lastErr = "transport: " + perr.Error()
	} else {
		lastErr = fmt.Sprintf("HTTP %d", code)
	}
	if perr == nil && code >= 400 && code < 500 && code != http.StatusTooManyRequests {
		// 4xx(非429) 永久失败：直接 DEAD（td_v3 §9.5），不进熔断计数
		_ = d.dead(ctx, row, code, "permanent "+lastErr)
		logx.Infof("callback %s -> DEAD (%s)", row.CallbackNo, lastErr)
		return
	}
	// 429/5xx/超时 → 失败退避（attempt+1，间隔表），同时进熔断计数
	d.brk.Failure(row.MerchantID)
	d.finish(ctx, row, code, lastErr) // TODO: 429 尊重 Retry-After
}

// dead 终态回写（CAS：仅 DELIVERING 可置）
func (d *Deliverer) dead(ctx context.Context, row *model.CallbackLogTab, code int, lastErr string) error {
	q := d.DepS.Query
	res, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.ID.Eq(row.ID), q.CallbackLogTab.Status.Eq(consts.CallbackDelivering)).
		Updates(map[string]interface{}{
			"status":         consts.CallbackDead,
			"attempt_count":  int(row.AttemptCount) + 1,
			"last_http_code": code,
			"last_error":     lastErr,
			"updated_at":     time.Now(),
		})
	if err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		logx.Errorf("dead %s: DELIVERING 占用丢失", row.CallbackNo)
	}
	return nil
}

// finish 失败/成功回写（CAS：仅 DELIVERING 可回写）。
// 成功 → SUCCESS；失败按固定间隔表安排重试（微信支付式确定序列，不实时计算），
// 超出序列长度 → DEAD（td_optimization 反馈：间隔确定/可配置，不用函数算）
func (d *Deliverer) finish(ctx context.Context, row *model.CallbackLogTab, code int, lastErr string) error {
	q := d.DepS.Query
	attempt := int(row.AttemptCount) + 1
	now := time.Now()
	updates := map[string]interface{}{
		"attempt_count":  attempt,
		"last_http_code": code,
		"last_error":     lastErr,
		"updated_at":     now,
	}

	intervals := d.Svc.Config.RetryIntervals
	if len(intervals) == 0 {
		intervals = []int64{15}
	}
	// 2xx = 投递成功；否则按固定间隔表重试（微信支付式确定序列），超出序列 → DEAD
	status := consts.CallbackFailed
	if code >= 200 && code < 300 {
		status = consts.CallbackSuccess
		updates["delivered_at"] = now
	}
	idx := attempt - 1
	if status == consts.CallbackFailed {
		if idx < len(intervals) {
			updates["next_retry_at"] = now.Add(time.Duration(intervals[idx]) * time.Second)
		} else {
			status = consts.CallbackDead
		}
	}
	updates["status"] = status

	res, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.ID.Eq(row.ID), q.CallbackLogTab.Status.Eq(consts.CallbackDelivering)).
		Updates(updates)
	if err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		logx.Errorf("finish %s: DELIVERING 占用丢失", row.CallbackNo)
	}
	logx.Infof("callback %s attempt=%d -> %s (http=%d %s)", row.CallbackNo, attempt, status, code, lastErr)
	return nil
}

// scanDue 到期行扫描（下界截断：next_retry_at <= now，只捞已到点的行，行内闹钟各自到点；
// NULL = 首投 goroutine 未及处理的丢失行，同样视为到期）。
// 无每商家 SQL 配额：被扫出的行本轮必然离开窗口（投出→DELIVERING / 票满→调度退避+5s /
// 熔断→睡到 openUntil / 终态→DEAD），滞留行堆积在结构上不可能，配额属冗余。
// 复合索引 idx_callback_status_retry(status, next_retry_at) 服务本查询。
func (d *Deliverer) scanDue(ctx context.Context) ([]model.CallbackLogTab, error) {
	var rows []model.CallbackLogTab
	now := time.Now()
	f := d.DepS.Query.CallbackLogTab
	err := f.WithContext(ctx).
		Where(f.Status.In(consts.CallbackPending, consts.CallbackFailed)).
		Where(field.Or(f.NextRetryAt.IsNull(), f.NextRetryAt.Lte(now))).
		Order(f.NextRetryAt, f.ID).
		Limit(scanBatchLimit).
		Scan(&rows)
	return rows, err
}

// offloadRows 调度退避：票满 = 本服务容量问题，不计 attempt、不烧商家退避表，
// 推到 OffloadDelay±20% jitter 后重扫。抖动在 Go 侧逐行算（防同批行成群回摆再挤爆），
// 批次上限 50 行，逐行 UPDATE 代价可忽略。
func (d *Deliverer) offloadRows(ctx context.Context, rows []*model.CallbackLogTab) {
	if len(rows) == 0 {
		return
	}
	delay := time.Duration(d.Svc.Config.OffloadDelayMs) * time.Millisecond
	if delay <= 0 {
		delay = 5 * time.Second
	}
	now := time.Now()
	f := d.DepS.Query.CallbackLogTab
	for _, row := range rows {
		at := now.Add(time.Duration(float64(delay) * (0.8 + 0.4*rand.Float64())))
		if _, err := f.WithContext(ctx).
			Where(f.ID.Eq(row.ID), f.Status.In(consts.CallbackPending, consts.CallbackFailed)).
			Updates(map[string]interface{}{"next_retry_at": at, "updated_at": now}); err != nil {
			logx.Errorf("offload %d: %v", row.ID, err)
		}
	}
}

// pushRowsTo 行睡到 until（熔断跳闸期间到期/新到的行）+ 小抖动防恢复瞬间洪峰。
// 行离开扫描窗口，商家恢复（Allow 放行）后自然回来补投。
func (d *Deliverer) pushRowsTo(ctx context.Context, rows []*model.CallbackLogTab, until time.Time) {
	if len(rows) == 0 || until.IsZero() {
		return
	}
	jitter := time.Duration(float64(d.Svc.Config.OffloadDelayMs) / 1000 * 0.2 * float64(time.Second))
	if jitter <= 0 {
		jitter = time.Second
	}
	now := time.Now()
	f := d.DepS.Query.CallbackLogTab
	for _, row := range rows {
		at := until.Add(time.Duration(rand.Float64() * float64(jitter)))
		if _, err := f.WithContext(ctx).
			Where(f.ID.Eq(row.ID), f.Status.In(consts.CallbackPending, consts.CallbackFailed)).
			Updates(map[string]interface{}{"next_retry_at": at, "updated_at": now}); err != nil {
			logx.Errorf("sleep %d to %v: %v", row.ID, until, err)
		}
	}
}

// skipTerminal D3 终态跳过：订单已 CLOSED/CANCELED（状态机无出边，不可能再 CONFIRMED）
// → 支付确认回调失去意义，行直接落 DEAD 终态，不再反复投递。
// 返回 true = 已终态处理，跳过本轮投递。
func (d *Deliverer) skipTerminal(ctx context.Context, row *model.CallbackLogTab) bool {
	if row.EventType != eventTypeConfirmed {
		return false // 其他事件类型暂无终态判定
	}
	p, err := d.DepS.Query.PaymentsTab.WithContext(ctx).
		Where(d.DepS.Query.PaymentsTab.PayID.Eq(row.PayID)).First()
	if err != nil {
		return false // 订单查不到不拦截，照常投递由 post 记录错误
	}
	switch p.Status {
	case consts.PayStatusClosed, consts.PayStatusCanceled:
		_, _ = d.DepS.Query.CallbackLogTab.WithContext(ctx).
			Where(d.DepS.Query.CallbackLogTab.ID.Eq(row.ID),
				d.DepS.Query.CallbackLogTab.Status.In(consts.CallbackPending, consts.CallbackFailed)).
			Updates(map[string]interface{}{
				"status":     consts.CallbackDead,
				"last_error": "payment terminal (" + p.Status + "), callback dropped",
				"updated_at": time.Now(),
			})
		logx.Infof("callback %s -> DEAD（订单 %s 已终态 %s，跳过投递）", row.CallbackNo, row.PayID, p.Status)
		return true
	}
	return false
}

// dispatchPass 一轮派发：逐行 trySpawn，被拒的行返回给调用方（转入下一轮或调度退避）
func (d *Deliverer) dispatchPass(ctx context.Context, rows []*model.CallbackLogTab, pass dispatchPass) (int, []*model.CallbackLogTab) {
	spawned := 0
	missed := make([]*model.CallbackLogTab, 0)
	for _, row := range rows {
		switch d.trySpawn(ctx, row, pass) {
		case spawnSpawned:
			spawned++
		case spawnNoTicket, spawnRateLimited:
			missed = append(missed, row)
		case spawnLostRace:
			// 行已被其他 worker 认领，不归本轮调度
		}
	}
	return spawned, missed
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func fmtTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}
