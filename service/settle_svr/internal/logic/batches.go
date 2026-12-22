package logic

// 结算批次查询（GetBatch/ListBatches）实现；toProtoBatch 共用。

import (
	"context"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/service/settle_svr/internal/deps"
	"coin-pay/service/settle_svr/internal/svc"
	"coin-pay/service/settle_svr/settle"
	"gorm.io/gen"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewGetBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *GetBatchLogic {
	return &GetBatchLogic{
		ctx:    ctx,
		deps:   deps,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询结算批次
func (l *GetBatchLogic) GetBatch(in *settle.GetBatchReq) (*settle.GetBatchResp, error) {
	q := l.deps.Query
	b, err := q.SettlementBatchTab.WithContext(l.ctx).
		Where(q.SettlementBatchTab.BatchNo.Eq(in.BatchNo)).First()
	if err != nil {
		return nil, err
	}
	return &settle.GetBatchResp{Batch: toProtoBatch(b)}, nil
}

func toProtoBatch(b *model.SettlementBatchTab) *settle.Batch {
	executed := ""
	if b.ExecutedAt != nil {
		executed = b.ExecutedAt.Format(time.RFC3339)
	}
	return &settle.Batch{
		BatchNo: b.BatchNo, MerchantId: b.MerchantID, TokenAddr: b.TokenAddr,
		TotalAmount: b.TotalAmount, FeeAmount: b.FeeAmount, GasCost: b.GasCost,
		NetAmount: b.NetAmount, Status: b.Status, ExecutedAt: executed,
	}
}

type ListBatchesLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewListBatchesLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *ListBatchesLogic {
	return &ListBatchesLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

// 批次列表
func (l *ListBatchesLogic) ListBatches(in *settle.ListBatchesReq) (*settle.ListBatchesResp, error) {
	q := l.deps.Query
	page, size := int(in.Page), int(in.PageSize)
	if page <= 0 {
		page = 1
	}
	if size <= 0 || size > 100 {
		size = 20
	}
	cond := []gen.Condition{}
	if in.MerchantId > 0 {
		cond = append(cond, q.SettlementBatchTab.MerchantID.Eq(in.MerchantId))
	}
	if in.Status != "" {
		cond = append(cond, q.SettlementBatchTab.Status.Eq(in.Status))
	}
	rows, total, err := q.SettlementBatchTab.WithContext(l.ctx).
		Where(cond...).
		Order(q.SettlementBatchTab.ID.Desc()).
		FindByPage((page-1)*size, size)
	if err != nil {
		return nil, err
	}
	resp := &settle.ListBatchesResp{Total: total}
	for _, b := range rows {
		resp.Batches = append(resp.Batches, toProtoBatch(b))
	}
	return resp, nil
}
