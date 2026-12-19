// order_svr 定时任务：支付窗口过期扫描 + 扫链缓冲期关单
// WAITING_PAYMENT --expire_at--> EXPIRED；EXPIRED --expire_at+scan_buffer--> CLOSED（td_v3 §8.1）
package cron

import (
	"time"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start() {
	go expireScan()
}

func expireScan() {
	// TODO: 每轮 UPDATE payments_tab SET status='EXPIRED' WHERE status='WAITING_PAYMENT' AND expire_at < now()
	//       以及 EXPIRED 且 now > expire_at + scan_buffer → CLOSED（closed_at=now，地址 reuse_ready_at 起算）
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for range t.C {
		logx.Debug("order expiry scan tick")
	}
}
