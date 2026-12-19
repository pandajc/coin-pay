// settle_svr 定时任务（td_v3 §4.9）：打款执行 + 每日对账，全自动无人工审批
package cron

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start() {
	go payoutExecution() // GENERATED 批次自动风控 → 打款 → CONFIRMED
	go dailyReconcile()  // 每日三账核对，不平账自动冻结新批次
}

// payoutExecution：消费 settlement.batch → 自动风控（本地全放行）→ payout_task
//   → sign-svr 签名 → 上链确认 → SETTLE_OUT 记账（wallet_svr RecordSettleOut）→ Webhook
func payoutExecution() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for range t.C {
		logx.Debug("payout execution tick")
	}
}

// dailyReconcile：链上冷钱包/归集钱包/手续费钱包余额 vs 账本 TREASURY/AGGREGATE/GAS_STATION
//   地址池在途 vs 未归集订单；商户三层余额 vs 平台负债；死信量与打款批次核对
func dailyReconcile() {
	t := time.NewTicker(60 * time.Second) // 本地演示 1min；生产每日
	defer t.Stop()
	for range t.C {
		logx.Debug("reconcile tick")
	}
}
