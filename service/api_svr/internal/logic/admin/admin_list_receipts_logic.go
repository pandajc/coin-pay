// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package admin

import (
	"context"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type AdminListReceiptsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 异常资金流水查询（review=1 待处理 / 0 仅记录备案）
func NewAdminListReceiptsLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *AdminListReceiptsLogic {
	return &AdminListReceiptsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *AdminListReceiptsLogic) AdminListReceipts(req *types.AdminListReceiptsReq) (resp *types.AdminListReceiptsResp, err error) {
	q := l.deps.Query
	page := int(req.Page)
	if page <= 0 {
		page = 1
	}
	size := int(req.PageSize)
	if size <= 0 || size > 100 {
		size = 20
	}

	tx := q.TxReceiptTab.WithContext(l.ctx).Where(q.TxReceiptTab.ReviewFlag.Eq(int16(req.Review)))
	total, err := tx.Count()
	if err != nil {
		return nil, err
	}
	rows, err := tx.Offset((page - 1) * size).Limit(size).Order(q.TxReceiptTab.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}

	items := make([]types.Receipt, 0, len(rows))
	for _, r := range rows {
		items = append(items, types.Receipt{
			Id:             r.ID,
			ChainId:        r.ChainID,
			TxHash:         r.TxHash,
			FromAddr:       r.FromAddr,
			ToAddr:         r.ToAddr,
			TokenAddr:      r.TokenAddr,
			Amount:         r.Amount,
			Status:         r.Status,
			ReviewFlag:     int32(r.ReviewFlag),
			MismatchReason: r.MismatchReason,
			BoundPayId:     r.BoundPayID,
			BlockNumber:    r.BlockNumber,
		})
	}
	return &types.AdminListReceiptsResp{Total: total, Items: items}, nil
}
