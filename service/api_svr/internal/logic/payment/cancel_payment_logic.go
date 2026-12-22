// 商家取消支付单（td_v3 §4 订单取消）：
//  1. HMAC ctx 取 merchant_id，归属校验（只能取消自己的支付单）
//  2. 幂等：已 CANCELED 直接成功；CONFIRMED/CLOSED 终态拒绝
//  3. order_svr 状态机 CAS WAITING_PAYMENT → CANCELED（写 closed_at）
//  4. 地址不立即释放：order_svr cron 置冷却起点 → wallet_svr 到期回 FREE
//     （冷却期内迟到付款按异常资金"待处理"分级，td_v3 §0.2）
package payment

import (
	"context"
	"fmt"

	"coin-pay/common/consts"
	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/middleware"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	order "coin-pay/service/order_svr/order_client"

	"github.com/zeromicro/go-zero/core/logx"
)

type CancelPaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewCancelPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *CancelPaymentLogic {
	return &CancelPaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

func (l *CancelPaymentLogic) CancelPayment(req *types.CancelPaymentReq) (*types.CancelPaymentResp, error) {
	merchantID, ok := middleware.MerchantIDFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("unauthorized")
	}

	p, err := l.deps.Order.GetPayment(l.ctx, &order.GetPaymentReq{PayId: req.PayId})
	if err != nil {
		return nil, fmt.Errorf("payment not found")
	}
	if p.MerchantId != merchantID {
		// 归属不匹配按不存在返回，避免泄露他人 pay_id 有效性
		return nil, fmt.Errorf("payment not found")
	}
	switch p.Status {
	case consts.PayStatusCanceled:
		return &types.CancelPaymentResp{Ok: true, PayId: p.PayId, Status: p.Status}, nil // 幂等成功
	case consts.PayStatusConfirmed, consts.PayStatusClosed:
		return nil, fmt.Errorf("payment %s already %s, cannot cancel", p.PayId, p.Status)
	}

	resp, err := l.deps.Order.UpdatePaymentStatus(l.ctx, &order.UpdatePaymentStatusReq{
		PayId:    req.PayId,
		ToStatus: consts.PayStatusCanceled,
	})
	if err != nil {
		return nil, err
	}
	l.Infof("payment %s canceled by merchant %d", req.PayId, merchantID)
	return &types.CancelPaymentResp{Ok: resp.Ok, PayId: req.PayId, Status: resp.Status}, nil
}
