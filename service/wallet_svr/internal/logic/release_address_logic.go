// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"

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
	res := l.svcCtx.DB.WithContext(l.ctx).Exec(
		`UPDATE address_pool_tab
		    SET status = 1, bound_pay_id = '', updated_at = now()
		  WHERE id = $1 AND bound_pay_id = $2 AND status = 2`,
		in.AddressId, in.PayId)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, errors.New("address not BOUND to this pay_id (already released?)")
	}

	logx.Infof("address id=%d released from %s", in.AddressId, in.PayId)
	return &wallet.ReleaseAddressResp{Ok: true}, nil
}
