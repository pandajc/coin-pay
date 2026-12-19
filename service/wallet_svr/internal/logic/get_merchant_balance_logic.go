package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetMerchantBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetMerchantBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantBalanceLogic {
	return &GetMerchantBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 商户三层余额查询（结算前风控校验）
func (l *GetMerchantBalanceLogic) GetMerchantBalance(in *wallet.GetMerchantBalanceReq) (*wallet.MerchantBalanceResp, error) {
	// todo: add your logic here and delete this line

	return &wallet.MerchantBalanceResp{}, nil
}
