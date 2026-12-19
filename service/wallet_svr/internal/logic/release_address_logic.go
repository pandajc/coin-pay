package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReleaseAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewReleaseAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReleaseAddressLogic {
	return &ReleaseAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 释放地址（订单取消且无在途余额）
func (l *ReleaseAddressLogic) ReleaseAddress(in *wallet.ReleaseAddressReq) (*wallet.ReleaseAddressResp, error) {
	// todo: add your logic here and delete this line

	return &wallet.ReleaseAddressResp{}, nil
}
