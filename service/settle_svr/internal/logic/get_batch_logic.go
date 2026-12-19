package logic

import (
	"context"

	"coin-pay/service/settle_svr/internal/svc"
	"coin-pay/service/settle_svr/settle"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetBatchLogic {
	return &GetBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询结算批次
func (l *GetBatchLogic) GetBatch(in *settle.GetBatchReq) (*settle.GetBatchResp, error) {
	// todo: add your logic here and delete this line

	return &settle.GetBatchResp{}, nil
}
