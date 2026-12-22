// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type UpdatePaymentStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// 状态机推进（chain-svr 缓冲期复活 / 过期扫描 / 关单；td_v3 §8.1）
func NewUpdatePaymentStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *UpdatePaymentStatusLogic {
	return &UpdatePaymentStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

// 合法迁移表
var transitions = map[string]bool{
	"WAITING_PAYMENT:CONFIRMED": true, // 窗口内入账确认
	"EXPIRED:CONFIRMED":         true, // 扫链缓冲期内复活（late_flag=1）
	"WAITING_PAYMENT:EXPIRED":   true, // 窗口到期
	"EXPIRED:CLOSED":            true, // 缓冲期结束关单
	"CREATED:CANCELED":          true,
	"WAITING_PAYMENT:CANCELED":  true,
}

func fmtNotFoundError() error {
	return errors.New("payment not found")
}

func (l *UpdatePaymentStatusLogic) UpdatePaymentStatus(in *order.UpdatePaymentStatusReq) (*order.UpdatePaymentStatusResp, error) {
	q := l.deps.Query
	p, err := q.PaymentsTab.WithContext(l.ctx).Where(q.PaymentsTab.PayID.Eq(in.PayId)).First()
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmtNotFoundError()
		}
		return nil, err
	}

	from := p.Status
	if !transitions[from+":"+in.ToStatus] {
		return nil, fmt.Errorf("illegal transition %s -> %s", from, in.ToStatus)
	}
	if in.ToStatus == "CONFIRMED" && in.TxHash == "" {
		return nil, errors.New("tx_hash required for CONFIRMED")
	}

	now := time.Now()
	updates := map[string]interface{}{"status": in.ToStatus, "updated_at": now}
	switch in.ToStatus {
	case "CONFIRMED":
		updates["tx_hash"] = in.TxHash
		updates["paid_amount"] = in.PaidAmount
		updates["confirmations"] = in.Confirmations
		updates["confirmed_at"] = now
		if in.Late {
			updates["late_flag"] = 1
		}
		if in.Overpaid {
			updates["overpaid_flag"] = 1
		}
	case "CLOSED":
		updates["closed_at"] = now
	case "CANCELED":
		// 终态时刻：地址复用冷却从此起算（SetClosedAddrCooldown → wallet_svr 释放）
		updates["closed_at"] = now
	}

	// CAS：带旧状态条件更新，防并发重复推进
	res, err := q.PaymentsTab.WithContext(l.ctx).
		Where(q.PaymentsTab.PayID.Eq(in.PayId), q.PaymentsTab.Status.Eq(from)).
		Updates(updates)
	if err != nil {
		return nil, err
	}
	if res.RowsAffected == 0 {
		return nil, fmt.Errorf("concurrent status change on %s", in.PayId)
	}

	logx.Infof("payment %s: %s -> %s (late=%v)", in.PayId, from, in.ToStatus, in.Late)
	return &order.UpdatePaymentStatusResp{Ok: true, Status: in.ToStatus}, nil
}
