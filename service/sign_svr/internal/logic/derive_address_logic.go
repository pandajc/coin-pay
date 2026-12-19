package logic

import (
	"context"

	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
)

type DeriveAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeriveAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeriveAddressLogic {
	return &DeriveAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 派生收款地址（内存派生，不落盘私钥）
func (l *DeriveAddressLogic) DeriveAddress(in *sign.DeriveAddressReq) (*sign.DeriveAddressResp, error) {
	// todo: add your logic here and delete this line

	return &sign.DeriveAddressResp{}, nil
}
