// callback_svr：回调投递 worker（纯 worker，不监听端口；编号预留 :8086）
// 职责（td_v3 §9）：消费 Kafka payment.confirmed → callback_log_tab(PENDING)
//   → 按 merchantId 独立并发池 + per-merchant 熔断投递 → 2xx 成功 / 退避重试(cpay:delay:*) / 死信
package main

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func main() {
	logx.Info("callback_svr worker starting")

	// TODO: 启动恢复——扫描 callback_log_tab IN (PENDING, FAILED) 按 next_retry_at 重建投递
	// TODO: Kafka 消费组订阅 payment.confirmed（handler 成功才 commit）
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		// TODO: cpay:delay:payment.confirmed 到期扫描（Lua 原子取出 → 回投 topic）
		logx.Debug("callback dispatch tick")
	}
}
