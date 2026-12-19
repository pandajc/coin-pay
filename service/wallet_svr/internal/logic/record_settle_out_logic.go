package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type RecordSettleOutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRecordSettleOutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RecordSettleOutLogic {
	return &RecordSettleOutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 结算出账记账：借 商户Available / 贷 冷钱包（settle-svr 打款确认后调用）
func (l *RecordSettleOutLogic) RecordSettleOut(in *wallet.RecordSettleOutReq) (*wallet.RecordSettleOutResp, error) {
	// todo: add your logic here and delete this line

	return &wallet.RecordSettleOutResp{}, nil
}
