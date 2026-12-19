package logic

import (
	"context"

	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPaymentLogic {
	return &GetPaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 按 pay_id 查询支付单
func (l *GetPaymentLogic) GetPayment(in *order.GetPaymentReq) (*order.GetPaymentResp, error) {
	// todo: add your logic here and delete this line

	return &order.GetPaymentResp{}, nil
}
