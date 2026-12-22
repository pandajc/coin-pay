// Package deliver 回调投递管线（td_v3 §7.2 / §9.3-9.5）
// 流程：payment.confirmed 事件 → callback_log_tab（callback_no 幂等）→ CAS 占用 DELIVERING
//
//	→ HMAC 签名 POST 商家端点 → 2xx SUCCESS / 4xx(非429) DEAD / 5xx·超时·429 退避重试 → 耗尽 DEAD
package deliver

import (
	"bytes"
	"coin-pay/common/consts"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"coin-pay/common/dao/model"
	coinhmac "coin-pay/common/hmac"
	"coin-pay/common/mq"
	"coin-pay/service/callback_svr/internal/deps"
	"coin-pay/service/callback_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gen/field"
	"gorm.io/gorm"
)

const eventTypeConfirmed = "PAYMENT_CONFIRMED"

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
	Svc  *svc.ServiceContext // 仅 Config（重试间隔表）；其余依赖走 deps
	DepS *deps.Deps
}

func New(s *svc.ServiceContext, dep *deps.Deps) *Deliverer {
	return &Deliverer{Svc: s, DepS: dep}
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

// ScanDue 重试/恢复扫描：取到期的 PENDING/FAILED 行重新投递（启动恢复 + 定时器共用）
func (d *Deliverer) ScanDue(ctx context.Context) (int, error) {
	var rows []model.CallbackLogTab
	now := time.Now()
	f := d.DepS.Query.CallbackLogTab.NextRetryAt
	err := d.DepS.Query.CallbackLogTab.WithContext(ctx).
		Where(d.DepS.Query.CallbackLogTab.Status.In(consts.CallbackPending, consts.CallbackFailed)).
		Where(field.Or(f.IsNull(), f.Lte(now))).
		Order(d.DepS.Query.CallbackLogTab.ID).
		Limit(50).
		Scan(&rows)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range rows {
		if d.skipTerminal(ctx, &rows[i]) {
			continue
		}
		if err := d.deliver(ctx, &rows[i]); err != nil {
			logx.Errorf("deliver %s: %v", rows[i].CallbackNo, err)
			continue
		}
		n++
	}
	return n, nil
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
		return false // 订单查不到不拦截，照常投递由 deliver 记录错误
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

// ResetStaleDelivering 启动恢复：把崩溃遗留在 DELIVERING 的行放回 FAILED（下轮扫描续投）。
// 单实例 worker，启动时存在的 DELIVERING 行必为上次进程中断的孤儿；
// attempt_count 不变，重试预算不受影响（td_v3 §9.7）。
func (d *Deliverer) ResetStaleDelivering(ctx context.Context) (int64, error) {
	now := time.Now()
	res, err := d.DepS.Query.CallbackLogTab.WithContext(ctx).
		Where(d.DepS.Query.CallbackLogTab.Status.Eq(consts.CallbackDelivering)).
		Updates(map[string]interface{}{
			"status":        consts.CallbackFailed,
			"next_retry_at": now,
			"updated_at":    now,
		})
	return res.RowsAffected, err
}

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
		//   终态（SUCCESS/DEAD）→ 无事可做；非终态（PENDING/FAILED/DELIVERING）→
		//   重试节奏归 ScanDue 按 next_retry_at 退避表调度，防止绕过退避反复打商家端点（D3）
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

	return d.deliver(ctx, row)
}

// deliver 投递单行：CAS 占用 → POST → 分类回写（SUCCESS/FAILED+退避/DEAD）
func (d *Deliverer) deliver(ctx context.Context, row *model.CallbackLogTab) error {
	q := d.DepS.Query
	// CAS 占用：仅 PENDING/FAILED 可进入 DELIVERING，防 consumer 与 scanner 重复投递
	res, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.ID.Eq(row.ID),
			q.CallbackLogTab.Status.In(consts.CallbackPending, consts.CallbackFailed)).
		Updates(map[string]interface{}{"status": consts.CallbackDelivering, "updated_at": time.Now()})
	if err != nil {
		return err
	}
	if res.RowsAffected == 0 {
		return nil // 已被其他 worker 处理
	}

	m, err := q.MerchantTab.WithContext(ctx).Where(q.MerchantTab.ID.Eq(row.MerchantID)).First()
	if err != nil {
		return d.finish(ctx, row, 0, "load merchant: "+err.Error())
	}

	attempt := int(row.AttemptCount) + 1
	ts := fmt.Sprintf("%d", time.Now().Unix())
	// api_secret_enc → AES-256-GCM 解密后作 HMAC key（历史明文行 Decrypt 原样返回兼容）
	sec, derr := d.DepS.Box.Decrypt(m.APISecretEnc)
	if derr != nil {
		return d.finish(ctx, row, 0, "decrypt api secret: "+derr.Error())
	}
	stringToSign := coinhmac.BuildOutgoingStringToSign(ts, []byte(row.Payload))
	sig := coinhmac.SignString(sec, stringToSign)

	req, rErr := http.NewRequest(http.MethodPost, row.TargetURL, bytes.NewReader([]byte(row.Payload)))
	if rErr != nil {
		return d.finish(ctx, row, 0, "build request: "+rErr.Error())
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
		return d.finish(ctx, row, code, "")
	}

	lastErr := ""
	if perr != nil {
		lastErr = "transport: " + perr.Error()
	} else {
		lastErr = fmt.Sprintf("HTTP %d", code)
	}
	if perr == nil && code >= 400 && code < 500 && code != http.StatusTooManyRequests {
		// 4xx(非429) 永久失败：直接 DEAD（td_v3 §9.5）
		dead := map[string]interface{}{
			"status":         consts.CallbackDead,
			"attempt_count":  attempt,
			"last_http_code": code,
			"last_error":     "permanent " + lastErr,
			"updated_at":     time.Now(),
		}
		if _, err := q.CallbackLogTab.WithContext(ctx).
			Where(q.CallbackLogTab.ID.Eq(row.ID), q.CallbackLogTab.Status.Eq(consts.CallbackDelivering)).
			Updates(dead); err != nil {
			return err
		}
		logx.Infof("callback %s -> DEAD (%s)", row.CallbackNo, lastErr)
		return nil
	}
	// 429/5xx/超时 → 按固定间隔表重试（finish 内部判断耗尽）；TODO: 429 尊重 Retry-After
	return d.finish(ctx, row, code, lastErr)
}

// finish 回写结果（CAS：仅 DELIVERING 可回写）。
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
