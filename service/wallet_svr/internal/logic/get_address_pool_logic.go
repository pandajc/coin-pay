// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"
	"time"

	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetAddressPoolLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// 按地址/ID 查地址池（chain-svr 布隆命中后反查兜底）
func NewGetAddressPoolLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetAddressPoolLogic {
	return &GetAddressPoolLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAddressPoolLogic) GetAddressPool(in *wallet.GetAddressPoolReq) (*wallet.GetAddressPoolResp, error) {
	q := l.svcCtx.Query
	t := q.AddressPoolTab.WithContext(l.ctx)
	switch {
	case in.AddressId > 0:
		t = t.Where(q.AddressPoolTab.ID.Eq(in.AddressId))
	case in.Addr != "":
		t = t.Where(q.AddressPoolTab.Addr.Eq(in.Addr))
	default:
		return nil, errors.New("address_id or addr required")
	}

	p, err := t.First()
	if err != nil {
		return nil, err
	}

	return &wallet.GetAddressPoolResp{
		Pool: &wallet.AddressPool{
			AddressId:     p.ID,
			ChainId:       p.ChainID,
			DeriveIndex:   p.DeriveIndex,
			Addr:          p.Addr,
			Status:        int32(p.Status), // 0=SEEDING 1=FREE 2=BOUND 3=SWEEPING 4=SWEEPED
			BoundPayId:    p.BoundPayID,
			Balance:       p.Balance,
			NativeBalance: p.NativeBalance,
			ReuseReadyAt:  fmtTimePtr(p.ReuseReadyAt),
		},
	}, nil
}

func fmtTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}
