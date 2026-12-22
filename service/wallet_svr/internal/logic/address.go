package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	"coin-pay/common/dao/model"
	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// 地址池域：申请（CAS+耗尽补给）/释放/查询 + logic 业务依赖持有。

// logicDeps logic 层业务依赖（di 启动注入；svc.ServiceContext 只保留全局资源）。
// 池耗尽同步补给 fallback 需要 Deriver。
var logicDeps *deps.Deps

func InitDeps(d *deps.Deps) { logicDeps = d }

func Deps() *deps.Deps { return logicDeps }

type AcquireAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// CAS 分配 FREE 地址并绑定支付单（复用前余额校验由释放侧保证）
func NewAcquireAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *AcquireAddressLogic {
	return &AcquireAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

func (l *AcquireAddressLogic) AcquireAddress(in *wallet.AcquireAddressReq) (*wallet.AcquireAddressResp, error) {
	// 统一走 repo.Acquire：事务内 FOR UPDATE SKIP LOCKED 抢 FREE 地址并绑定。
	// repo 层负责清 reuse_ready_at（绑定即新生命周期）；此处不再手写 CAS（R2），
	// 2026-12-22 实测：手写版不清冷却残留 → 释放 cron 4s 后把刚绑定的地址误放回 FREE。
	addrID, addr, err := l.deps.Repos.Address.Acquire(l.ctx, in.ChainId, in.PayId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 池耗尽：同步兜底补给一批（cron 之外的即时自愈；sign_svr 不可用时才真正失败）
			logx.Infof("chain=%d pool exhausted, 同步补给一批…", in.ChainId)
			if _, dErr := Deps().Deriver.GenerateBatch(l.ctx, in.ChainId); dErr != nil {
				return nil, fmt.Errorf("address pool exhausted and derive failed: %w", dErr)
			}
			// 补给成功 → 重试一次 CAS
			addrID, addr, err = l.deps.Repos.Address.Acquire(l.ctx, in.ChainId, in.PayId)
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

type ReleaseAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// 释放地址（订单取消且无在途余额时回 FREE）
func NewReleaseAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *ReleaseAddressLogic {
	return &ReleaseAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ReleaseAddressLogic) ReleaseAddress(in *wallet.ReleaseAddressReq) (*wallet.ReleaseAddressResp, error) {
	res, err := l.deps.Query.AddressPoolTab.WithContext(l.ctx).
		Where(l.deps.Query.AddressPoolTab.ID.Eq(in.AddressId),
			l.deps.Query.AddressPoolTab.BoundPayID.Eq(in.PayId),
			l.deps.Query.AddressPoolTab.Status.Eq(2)).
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

type GetAddressPoolLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// 按地址/ID 查地址池（chain-svr 布隆命中后反查兜底）
func NewGetAddressPoolLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *GetAddressPoolLogic {
	return &GetAddressPoolLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetAddressPoolLogic) GetAddressPool(in *wallet.GetAddressPoolReq) (*wallet.GetAddressPoolResp, error) {
	q := l.deps.Query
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
