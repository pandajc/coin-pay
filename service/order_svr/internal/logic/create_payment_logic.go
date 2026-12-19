package logic

import (
	"context"

	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreatePaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePaymentLogic {
	return &CreatePaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 幂等创建支付单（idem_key 冲突返回原单），内部调 wallet_svr AcquireAddress
func (l *CreatePaymentLogic) CreatePayment(in *order.CreatePaymentReq) (*order.CreatePaymentResp, error) {
	// todo: add your logic here and delete this line

	return &order.CreatePaymentResp{}, nil
}
