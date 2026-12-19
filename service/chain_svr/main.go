// chain_svr：链监听 worker（纯 worker，不监听端口；编号预留 :8085）
// 职责（td_v3 §4.2）：轮询 Transfer 日志 → 全量布隆过滤 → 链ID/金额/确认数校验
//   → 落 tx_receipt_tab（幂等 tx_hash）→ 发 Kafka payment.confirmed
//   → 消费 wallet.address.created 同步布隆并确认地址批次
package main

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func main() {
	logx.Info("chain_svr worker starting")

	// TODO: 启动时从 Redis cpay:bloom:meta + 分片快照加载布隆；缺失则 DB 全量重建
	// TODO: checkpoint 从 lastConfirmedBlock+1 起轮询（轮询间隔配置，WS 订阅可选）
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		// TODO: rpc.FetchLogs → 布隆过滤 → DB 确认 → 入账判定（正常/缓冲期复活/异常资金两级分级）
		logx.Debug("chain scan tick")
	}
}
