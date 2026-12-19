package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAddressPoolLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetAddressPoolLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAddressPoolLogic {
	return &GetAddressPoolLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 按地址/ID 查地址池（chain-svr 布隆命中后反查兜底）
func (l *GetAddressPoolLogic) GetAddressPool(in *wallet.GetAddressPoolReq) (*wallet.GetAddressPoolResp, error) {
	// todo: add your logic here and delete this line

	return &wallet.GetAddressPoolResp{}, nil
}
