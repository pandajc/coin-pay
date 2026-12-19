package logic

import (
	"context"

	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type UpdatePaymentStatusLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdatePaymentStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePaymentStatusLogic {
	return &UpdatePaymentStatusLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 状态机推进（chain-svr 缓冲期复活 / 过期扫描 / 关单）
func (l *UpdatePaymentStatusLogic) UpdatePaymentStatus(in *order.UpdatePaymentStatusReq) (*order.UpdatePaymentStatusResp, error) {
	// todo: add your logic here and delete this line

	return &order.UpdatePaymentStatusResp{}, nil
}
