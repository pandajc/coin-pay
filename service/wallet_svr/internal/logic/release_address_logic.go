// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"

	"coin-pay/common/dao/model"
	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
)

type ReleaseAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// 释放地址（订单取消且无在途余额时回 FREE）
func NewReleaseAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReleaseAddressLogic {
	return &ReleaseAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReleaseAddressLogic) ReleaseAddress(in *wallet.ReleaseAddressReq) (*wallet.ReleaseAddressResp, error) {
	res, err := l.svcCtx.Query.AddressPoolTab.WithContext(l.ctx).
		Where(l.svcCtx.Query.AddressPoolTab.ID.Eq(in.AddressId),
			l.svcCtx.Query.AddressPoolTab.BoundPayID.Eq(in.PayId),
			l.svcCtx.Query.AddressPoolTab.Status.Eq(2)).
		Updates(model.AddressPoolTab{Status: 1, BoundPayID: ""})
	if err != nil {
		return nil, err
	}
	if res.RowsAffected == 0 {
		return nil, errors.New("address not BOUND to this pay_id (already released?)")
	}

	logx.Infof("address id=%d released from %s", in.AddressId, in.PayId)
	return &wallet.ReleaseAddressResp{Ok: true}, nil
}
