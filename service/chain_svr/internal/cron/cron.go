// chain_svr 定时任务：扫链 + 定期归集 + 退款执行（全部自动，无人工介入）
package cron

import (
	"context"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/service/chain_svr/internal/deps"
	"coin-pay/service/chain_svr/internal/refund"
	"coin-pay/service/chain_svr/internal/scan"
	"coin-pay/service/chain_svr/internal/svc"
	"coin-pay/service/chain_svr/internal/sweep"

	"github.com/ethereum/go-ethereum/common"
	"github.com/zeromicro/go-zero/core/logx"
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	sc := scan.New(svcCtx, d.Query, d.Repos, d.Broker, d.Chain, d.Signer)
	if sc.Enabled() {
		go sc.Run(ctx, time.Duration(svcCtx.Config.Scan.IntervalMs)*time.Millisecond)
	} else {
		logx.Info("[scan] 未配置 Chain.RpcURL/TokenAddrs，扫链关闭")
	}

	sw := sweep.New(svcCtx, d.Query, d.Repos, d.Signer, d.Broker, d.Chain)
	if sw.Enabled() {
		go sw.Run(ctx, time.Duration(svcCtx.Config.Sweep.IntervalMs)*time.Millisecond)
	} else {
		logx.Info("[sweep] 未配置 Chain.RpcURL，归集关闭")
	}

	rf := refund.New(svcCtx, d.Query, d.Repos, d.Signer, d.Chain)
	if rf.Enabled() {
		go rf.Run(ctx, time.Duration(svcCtx.Config.Refund.IntervalMs)*time.Millisecond)
	} else {
		logx.Info("[refund] 未配置 Chain.RpcURL，退款执行关闭")
	}

	if d.Chain != nil && svcCtx.Config.Chain.RpcURL != "" {
		go balanceSnapshotRound(ctx, svcCtx, d)
	} else {
		logx.Info("[snapshot] 未配置 Chain.RpcURL，余额快照关闭")
	}
}

// balanceSnapshotRound 地址余额快照（td_v3 §4.5，2026-12-27 落地）：
// 每轮按 last_balance_at 轮转采样 BatchSize 个地址：
//   - native_balance：全状态地址都刷（gas 尘埃/异常 native 入账发现）
//   - balance（代币）：非 FREE 且有绑定单的地址按订单代币刷（复用保险与释放校验的判据）；
//     FREE 地址保留上次快照（释放校验已保证 FREE 时为 0），多代币不互相覆盖
//
// 写的是快照列而非地址状态，不动 wallet_svr 的地址状态机唯一写者语义。
func balanceSnapshotRound(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	interval := time.Duration(svcCtx.Config.Snapshot.IntervalMs) * time.Millisecond
	if interval <= 0 {
		interval = time.Minute
	}
	batchSize := int(svcCtx.Config.Snapshot.BatchSize)
	if batchSize <= 0 {
		batchSize = 200
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			snapshotOnce(ctx, d, batchSize)
		}
	}
}

func snapshotOnce(ctx context.Context, d *deps.Deps, batchSize int) {
	rows, err := d.Repos.Address.ListSnapshotBatch(ctx, batchSize)
	if err != nil {
		logx.Errorf("[snapshot] list: %v", err)
		return
	}
	now := time.Now()
	for _, row := range rows {
		addr := common.HexToAddress(row.Addr)
		native, err := d.Chain.NativeBalance(ctx, addr)
		if err != nil {
			logx.Errorf("[snapshot] native %s: %v", row.Addr, err)
			continue
		}
		if err := d.Repos.Address.SaveNativeSnapshot(ctx, row.ID, chain.WeiToDecimal18(native), now); err != nil {
			logx.Errorf("[snapshot] save native %s: %v", row.Addr, err)
			continue
		}
		// 代币快照：非 FREE 绑定地址按其绑定订单的代币查（FREE 保留上次快照）
		if row.Status == consts.AddrFree || row.BoundPayID == "" {
			continue
		}
		pay, err := d.Repos.Payment.GetByPayID(ctx, row.BoundPayID)
		if err != nil || pay.TokenAddr == "" {
			continue // 绑定单丢失/无代币：仅保留 native 快照
		}
		tokBal, err := d.Chain.TokenBalance(ctx, common.HexToAddress(pay.TokenAddr), addr)
		if err != nil {
			logx.Errorf("[snapshot] token %s: %v", row.Addr, err)
			continue
		}
		if err := d.Repos.Address.SaveTokenSnapshot(ctx, row.ID, chain.WeiToDecimal18(tokBal), now); err != nil {
			logx.Errorf("[snapshot] save token %s: %v", row.Addr, err)
		}
	}
}
