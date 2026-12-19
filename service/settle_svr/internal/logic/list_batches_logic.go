package logic

import (
	"context"

	"coin-pay/service/settle_svr/internal/svc"
	"coin-pay/service/settle_svr/settle"

	"github.com/zeromicro/go-zero/core/logx"
)

type ListBatchesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewListBatchesLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListBatchesLogic {
	return &ListBatchesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 批次列表
func (l *ListBatchesLogic) ListBatches(in *settle.ListBatchesReq) (*settle.ListBatchesResp, error) {
	// todo: add your logic here and delete this line

	return &settle.ListBatchesResp{}, nil
}
