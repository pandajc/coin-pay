// Package deliver 回调投递管线（td_v3 §7.2 / §9.3-9.5）
// 流程：payment.confirmed 事件 → callback_log_tab（callback_no 幂等）→ CAS 占用 DELIVERING
//   → HMAC 签名 POST 商家端点 → 2xx SUCCESS / 4xx(非429) DEAD / 5xx·超时·429 退避重试 → 耗尽 DEAD
package deliver

import (
	"bytes"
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
	Svc *svc.ServiceContext
}

func New(s *svc.ServiceContext) *Deliverer {
	return &Deliverer{Svc: s}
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
	f := d.Svc.Query.CallbackLogTab.NextRetryAt
	err := d.Svc.Query.CallbackLogTab.WithContext(ctx).
		Where(d.Svc.Query.CallbackLogTab.Status.In("PENDING", "FAILED")).
		Where(field.Or(f.IsNull(), f.Lte(now))).
		Order(d.Svc.Query.CallbackLogTab.ID).
		Limit(50).
		Scan(&rows)
	if err != nil {
		return 0, err
	}
	n := 0
	for i := range rows {
		if err := d.deliver(ctx, &rows[i]); err != nil {
			logx.Errorf("deliver %s: %v", rows[i].CallbackNo, err)
			continue
		}
		n++
	}
	return n, nil
}

func (d *Deliverer) processConfirmed(ctx context.Context, pl EventPayload) error {
	q := d.Svc.Query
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
		if row.Status == "SUCCESS" || row.Status == "DEAD" {
			return nil // 已终态，事件重复投递
		}
	case gorm.ErrRecordNotFound == err:
		row = &model.CallbackLogTab{
			CallbackNo: no,
			PayID:      p.PayID,
			MerchantID: p.MerchantID,
			EventType:  eventTypeConfirmed,
			Payload:    string(body),
			TargetURL:  m.CallbackURL,
			Status:     "PENDING",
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
	q := d.Svc.Query
	// CAS 占用：仅 PENDING/FAILED 可进入 DELIVERING，防 consumer 与 scanner 重复投递
	res, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.ID.Eq(row.ID),
			q.CallbackLogTab.Status.In("PENDING", "FAILED")).
		Updates(map[string]interface{}{"status": "DELIVERING", "updated_at": time.Now()})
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
	// TODO(td_v3 §4.4)：api_secret_enc 当前为明文占位，接 KMS/AES 解密后替换
	sig := coinhmac.SignString(m.APISecretEnc, fmt.Sprintf("%s\n%s", ts, row.Payload))

	req, rErr := http.NewRequest(http.MethodPost, row.TargetURL, bytes.NewReader([]byte(row.Payload)))
	if rErr != nil {
		return d.finish(ctx, row, 0, "build request: "+rErr.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Event-Id", row.CallbackNo)
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", sig)

	resp, perr := d.Svc.HTTPClient.Do(req)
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
			"status":         "DEAD",
			"attempt_count":  attempt,
			"last_http_code": code,
			"last_error":     "permanent " + lastErr,
			"updated_at":     time.Now(),
		}
		if _, err := q.CallbackLogTab.WithContext(ctx).
			Where(q.CallbackLogTab.ID.Eq(row.ID), q.CallbackLogTab.Status.Eq("DELIVERING")).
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
	q := d.Svc.Query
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
	idx := attempt - 1
	status := "FAILED"
	if idx < len(intervals) {
		updates["status"] = status
		updates["next_retry_at"] = now.Add(time.Duration(intervals[idx]) * time.Second)
	} else {
		status = "DEAD"
		updates["status"] = status
	}
	if status == "SUCCESS" {
		updates["delivered_at"] = now
		updates["status"] = status
	}

	res, err := q.CallbackLogTab.WithContext(ctx).
		Where(q.CallbackLogTab.ID.Eq(row.ID), q.CallbackLogTab.Status.Eq("DELIVERING")).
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
