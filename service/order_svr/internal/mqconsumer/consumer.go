// Package mqconsumer order_svr MQ 消费：payment.confirmed → 支付单状态机推进
// （chain_svr 扫链判定后发事件；order_svr 只管状态机，2026-12-21 架构调整）
package mqconsumer

import (
	"coin-pay/common/consts"
	"context"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/common/mq"
	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

// ConfirmedPayload chain_svr scan.ConfirmedPayload 同 schema
type ConfirmedPayload struct {
	PayID       string `json:"pay_id"`
	TxHash      string `json:"tx_hash"`
	Amount      string `json:"amount"` // 实付（18 位 decimal，判定已由 chain_svr 完成）
	ChainID     int64  `json:"chain_id"`
	Token       string `json:"token"`
	Late        bool   `json:"late"`     // EXPIRED 缓冲期复活
	Overpaid    bool   `json:"overpaid"` // 多付
	ConfirmedAt string `json:"confirmed_at"`
}

type Consumer struct {
	Svc  *svc.ServiceContext
	deps *deps.Deps
}

func New(s *svc.ServiceContext, deps *deps.Deps) *Consumer {
	return &Consumer{Svc: s, deps: deps}
}

// Start 订阅 payment.confirmed（消费组 order_svr，at-least-once：处理成功才 commit）
func (c *Consumer) Start(ctx context.Context, broker *mq.Broker) error {
	if err := broker.EnsureTopics(mq.TopicPaymentConfirmed); err != nil {
		logx.Errorf("[order-consumer] ensure topics: %v", err)
	}
	return broker.Subscribe(ctx, mq.TopicPaymentConfirmed, "order_svr",
		func(ctx context.Context, evt mq.Event) error {
			var pl ConfirmedPayload
			if err := evt.DecodePayload(&pl); err != nil {
				logx.Errorf("[order-consumer] decode: %v（毒消息跳过）", err)
				return nil
			}
			return c.onConfirmed(ctx, pl)
		})
}

// onConfirmed 状态机推进：
//
//	WAITING_PAYMENT → CONFIRMED；EXPIRED → CONFIRMED 复活（late_flag=1）
//	CAS 条件更新，重复消费天然幂等
func (c *Consumer) onConfirmed(ctx context.Context, pl ConfirmedPayload) error {
	q := c.deps.Query
	now := time.Now()
	confirmedAt := now
	if t, err := time.Parse(time.RFC3339, pl.ConfirmedAt); err == nil {
		confirmedAt = t
	}

	// 正常路径：WAITING_PAYMENT → CONFIRMED
	res, err := q.PaymentsTab.WithContext(ctx).
		Where(q.PaymentsTab.PayID.Eq(pl.PayID), q.PaymentsTab.Status.Eq(consts.PayStatusWaitingPayment)).
		Updates(model.PaymentsTab{Status: "CONFIRMED",
			TxHash:        &pl.TxHash,
			PaidAmount:    pl.Amount,
			Confirmations: 0,
			ConfirmedAt:   &confirmedAt})
	if err != nil {
		return err
	}
	if res.RowsAffected > 0 {
		if pl.Overpaid {
			_, _ = q.PaymentsTab.WithContext(ctx).
				Where(q.PaymentsTab.PayID.Eq(pl.PayID)).
				Updates(model.PaymentsTab{OverpaidFlag: 1})
		}
		logx.Infof("[order] pay=%s CONFIRMED tx=%s paid=%s", pl.PayID, pl.TxHash, pl.Amount)
		return nil
	}

	// 复活路径：EXPIRED → CONFIRMED（late_flag=1，td_v3 §8.1）
	res, err = q.PaymentsTab.WithContext(ctx).
		Where(q.PaymentsTab.PayID.Eq(pl.PayID), q.PaymentsTab.Status.Eq(consts.PayStatusExpired)).
		Updates(model.PaymentsTab{Status: consts.PayStatusConfirmed, LateFlag: 1,
			TxHash: &pl.TxHash, PaidAmount: pl.Amount, ConfirmedAt: &confirmedAt})
	if err != nil {
		return err
	}
	if res.RowsAffected > 0 {
		logx.Infof("[order] pay=%s LATE 复活 CONFIRMED tx=%s", pl.PayID, pl.TxHash)
		return nil
	}

	logx.Infof("[order] pay=%s 状态机无需推进（已 CONFIRMED/终态），事件忽略", pl.PayID)
	return nil
}
