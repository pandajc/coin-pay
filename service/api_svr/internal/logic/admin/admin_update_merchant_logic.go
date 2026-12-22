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

type AdminUpdateMerchantLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 修改商家配置（费率/回调地址/打款地址/状态）
func NewAdminUpdateMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *AdminUpdateMerchantLogic {
	return &AdminUpdateMerchantLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *AdminUpdateMerchantLogic) AdminUpdateMerchant(req *types.AdminUpdateMerchantReq) (resp *types.AdminUpdateMerchantResp, err error) {
	q := l.deps.Query
	if _, err := q.MerchantTab.WithContext(l.ctx).Where(q.MerchantTab.ID.Eq(req.Id)).First(); err != nil {
		return nil, err
	}

	updates := map[string]interface{}{}
	if req.FeeRate != "" {
		updates["fee_rate"] = req.FeeRate
	}
	if req.CallbackUrl != "" {
		updates["callback_url"] = req.CallbackUrl
	}
	if req.PayoutAddr != "" {
		updates["payout_addr"] = req.PayoutAddr
	}
	if req.Status > 0 {
		updates["status"] = int16(req.Status)
	}
	if len(updates) > 0 {
		if _, err := q.MerchantTab.WithContext(l.ctx).Where(q.MerchantTab.ID.Eq(req.Id)).Updates(updates); err != nil {
			return nil, err
		}
	}

	return &types.AdminUpdateMerchantResp{Ok: true}, nil
}
