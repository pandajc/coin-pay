package logic

import (
	"context"

	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
)

type SignBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSignBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SignBatchLogic {
	return &SignBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 批量签名
func (l *SignBatchLogic) SignBatch(in *sign.SignBatchReq) (*sign.SignBatchResp, error) {
	// todo: add your logic here and delete this line

	return &sign.SignBatchResp{}, nil
}
