// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package payment

import (
	"context"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	order "coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPaymentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 商家查询支付单
func NewGetPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *GetPaymentLogic {
	return &GetPaymentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *GetPaymentLogic) GetPayment(req *types.GetPaymentReq) (resp *types.PaymentResp, err error) {
	p, err := l.deps.Order.GetPayment(l.ctx, &order.GetPaymentReq{PayId: req.PayId})
	if err != nil {
		return nil, err
	}
	return &types.PaymentResp{
		PayId:           p.PayId,
		Status:          p.Status,
		MerchantOrderNo: p.MerchantOrderNo,
		ExpectedAmount:  p.ExpectedAmount,
		PaidAmount:      p.PaidAmount,
		DepositAddr:     p.DepositAddr,
		Token:           p.TokenAddr,
		ChainId:         p.ChainId,
		ExpireAt:        p.ExpireAt,
	}, nil
}
