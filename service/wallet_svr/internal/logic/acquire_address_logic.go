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

type AcquireAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// CAS 分配 FREE 地址并绑定支付单（复用前余额校验由释放侧保证）
func NewAcquireAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AcquireAddressLogic {
	return &AcquireAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *AcquireAddressLogic) AcquireAddress(in *wallet.AcquireAddressReq) (*wallet.AcquireAddressResp, error) {
	// 原子分配：FOR UPDATE SKIP LOCKED 抢一条 FREE 地址并绑定（td_v3 §4.5）
	var row struct {
		ID   int64
		Addr string
	}
	res := l.svcCtx.DB.WithContext(l.ctx).Raw(
		`UPDATE address_pool_tab
		    SET status = 2, bound_pay_id = $1, updated_at = now()
		  WHERE id = (
		        SELECT id FROM address_pool_tab
		         WHERE chain_id = $2 AND status = 1
		         ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, addr`, in.PayId, in.ChainId).Scan(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 || row.ID == 0 {
		return nil, errors.New(
			"address pool exhausted: 无 FREE 地址（SEEDING 批次布隆确认后才转 FREE；批量生成 TODO td_v3 §4.2）")
	}

	logx.Infof("address %s (id=%d) bound to %s", row.Addr, row.ID, in.PayId)
	return &wallet.AcquireAddressResp{AddressId: row.ID, Addr: row.Addr}, nil
}
