// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"
	"errors"
	"fmt"

	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm/clause"
)

var errPoolExhausted = errors.New("pool exhausted")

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
	// 原子分配：事务内 FOR UPDATE SKIP LOCKED 抢一条 FREE 地址并绑定（td_v3 §4.5，全部走 gen DAO）
	q := l.svcCtx.Query
	var addrID int64
	var addr string

	err := q.Transaction(func(tx *query.Query) error {
		var ids []int64
		if err := tx.AddressPoolTab.WithContext(l.ctx).
			Where(tx.AddressPoolTab.ChainID.Eq(in.ChainId), tx.AddressPoolTab.Status.Eq(1)).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order(tx.AddressPoolTab.ID).
			Limit(1).
			Pluck(tx.AddressPoolTab.ID, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			return errPoolExhausted
		}
		addrID = ids[0]

		res, err := tx.AddressPoolTab.WithContext(l.ctx).
			Where(tx.AddressPoolTab.ID.Eq(addrID), tx.AddressPoolTab.Status.Eq(1)).
			Updates(model.AddressPoolTab{Status: 2, BoundPayID: in.PayId})
		if err != nil {
			return err
		}
		if res.RowsAffected == 0 {
			return errPoolExhausted
		}

		p, err := tx.AddressPoolTab.WithContext(l.ctx).
			Where(tx.AddressPoolTab.ID.Eq(addrID)).First()
		if err != nil {
			return err
		}
		addr = p.Addr
		return nil
	})
	if err != nil {
		if errors.Is(err, errPoolExhausted) {
			// 池耗尽：同步兜底补给一批（cron 之外的即时自愈；sign_svr 不可用时才真正失败）
			logx.Infof("chain=%d pool exhausted, 同步补给一批…", in.ChainId)
			if _, dErr := l.svcCtx.Deriver.GenerateBatch(l.ctx, in.ChainId); dErr != nil {
				return nil, fmt.Errorf("address pool exhausted and derive failed: %w", dErr)
			}
			// 补给成功 → 重试一次 CAS
			addrID, addr, err = l.retryAcquire(in)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	logx.Infof("address %s (id=%d) bound to %s", addr, addrID, in.PayId)
	return &wallet.AcquireAddressResp{AddressId: addrID, Addr: addr}, nil
}

// retryAcquire 补给后的第二次 CAS 抢占
func (l *AcquireAddressLogic) retryAcquire(in *wallet.AcquireAddressReq) (int64, string, error) {
	q := l.svcCtx.Query
	var ids []int64
	err := q.Transaction(func(tx *query.Query) error {
		if err := tx.AddressPoolTab.WithContext(l.ctx).
			Where(tx.AddressPoolTab.ChainID.Eq(in.ChainId), tx.AddressPoolTab.Status.Eq(1)).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order(tx.AddressPoolTab.ID).
			Limit(1).
			Pluck(tx.AddressPoolTab.ID, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			return errPoolExhausted
		}
		res, err := tx.AddressPoolTab.WithContext(l.ctx).
			Where(tx.AddressPoolTab.ID.Eq(ids[0]), tx.AddressPoolTab.Status.Eq(1)).
			Updates(model.AddressPoolTab{Status: 2, BoundPayID: in.PayId})
		if err != nil {
			return err
		}
		if res.RowsAffected == 0 {
			return errPoolExhausted
		}
		return nil
	})
	if err != nil {
		return 0, "", err
	}
	p, err := q.AddressPoolTab.WithContext(l.ctx).Where(q.AddressPoolTab.ID.Eq(ids[0])).First()
	if err != nil {
		return 0, "", err
	}
	return ids[0], p.Addr, nil
}
