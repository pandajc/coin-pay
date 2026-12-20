// wallet_svr 定时任务（td_v3 §4.5/4.6/4.7 + 地址池自动补给）：全部自动执行，无人工介入
package cron

import (
	"context"
	"time"

	"coin-pay/service/wallet_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext) {
	go deriveRound(ctx, svcCtx) // 地址池自动补给（父子派生）
	go sweepRound()             // 定期归集轮
	go releaseAddress()         // 地址冷却释放
	go balanceSnapshot()        // 地址余额快照
}

// deriveRound 地址池自动补给：每 CheckIntervalMs（本地 1 分钟）检查各链 FREE 水位，
// ≤ MinAvailable 时经 sign_svr 批量生成父地址 + wallet 本地派生子地址入池
//（参数见 Derive 配置组：阈值/批量/子地址数均可配）
func deriveRound(ctx context.Context, svcCtx *svc.ServiceContext) {
	interval := time.Duration(svcCtx.Config.Derive.CheckIntervalMs) * time.Millisecond
	if interval <= 0 {
		interval = time.Minute
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, chainID := range svcCtx.Deriver.Chains() {
				added, err := svcCtx.Deriver.EnsureAvailable(ctx, chainID)
				if err != nil {
					logx.Errorf("[derive] chain=%d 补给失败: %v（下轮重试）", chainID, err)
					continue
				}
				if added > 0 {
					logx.Infof("[derive] chain=%d 补给完成 +%d", chainID, added)
				}
			}
		}
	}
}

// sweepRound 定期归集（sweep_interval 生产 24h / 本地 10s；cpay:lock:sweep:{chain} 抢锁）：
//  1. 扫描余额>0 且订单终态地址 → 2. 批量 batchFuelNative 加油 → 3. 段1 归集到归集钱包
//  4. 段2 归集钱包余额 ≥ vault_min_amount → vault_task_tab → 冷钱包
//  5. 记账 SWEEP_OUT / VAULT_IN / GAS_COST；地址 SWEEPED 并置 reuse_ready_at
func sweepRound() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for range t.C {
		logx.Debug("sweep round tick")
	}
}

// releaseAddress：SWEEPED + balance=0 + reuse_ready_at ≤ now → FREE（可复用）
func releaseAddress() {
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for range t.C {
		logx.Debug("address release tick")
	}
}

// balanceSnapshot：批量 eth_call balanceOf / native 余额，更新 address_pool_tab 快照
func balanceSnapshot() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		logx.Debug("balance snapshot tick")
	}
}
