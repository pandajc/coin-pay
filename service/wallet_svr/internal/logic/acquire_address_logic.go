package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type AcquireAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewAcquireAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AcquireAddressLogic {
	return &AcquireAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CAS 分配 FREE 地址并绑定支付单（复用前余额校验）
func (l *AcquireAddressLogic) AcquireAddress(in *wallet.AcquireAddressReq) (*wallet.AcquireAddressResp, error) {
	// todo: add your logic here and delete this line

	return &wallet.AcquireAddressResp{}, nil
}
