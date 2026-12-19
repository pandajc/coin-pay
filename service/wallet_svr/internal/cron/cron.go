// wallet_svr 定时任务（td_v3 §4.5/4.6/4.7）：全部自动执行，无人工介入
package cron

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start() {
	go sweepRound()      // 定期归集轮
	go releaseAddress()  // 地址冷却释放
	go balanceSnapshot() // 地址余额快照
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
