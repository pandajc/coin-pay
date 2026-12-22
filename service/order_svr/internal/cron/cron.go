// order_svr 定时任务：支付窗口过期扫描 + 扫链缓冲期关单（td_v3 §0.2/§8.1）
// WAITING_PAYMENT --expire_at--> EXPIRED（扫链缓冲期内付款可复活，由 chain_svr 判定/order_svr 消费）；
// EXPIRED --expire_at+scan_buffer--> CLOSED（终态；closed_at 起算地址复用冷却）
package cron

import (
	"context"
	"time"

	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) {
	go expireScan(ctx, svcCtx, deps)
}

func expireScan(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) {
	interval := time.Duration(svcCtx.Config.ScanIntervalMs) * time.Millisecond
	if interval <= 0 {
		interval = 10 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			expireOnce(ctx, svcCtx, deps)
		}
	}
}

func expireOnce(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) {
	bufferMinutes := svcCtx.Config.ScanBufferMinutes
	cooldownMinutes := svcCtx.Config.AddrReuseCooldownMinutes
	if cooldownMinutes <= 0 {
		cooldownMinutes = 30
	}
	repos := deps.Repos
	if repos == nil {
		return
	}
	nExpire, err := repos.Payment.ExpireOverdue(ctx)
	if err != nil {
		logx.Errorf("[expire] WAITING→EXPIRED: %v", err)
	}
	nClose, err := repos.Payment.CloseExpired(ctx, bufferMinutes)
	if err != nil {
		logx.Errorf("[expire] EXPIRED→CLOSED: %v", err)
	}
	nCooldown, err := repos.Payment.SetClosedAddrCooldown(ctx, cooldownMinutes)
	if err != nil {
		logx.Errorf("[expire] closed addr cooldown: %v", err)
	}
	if nExpire+nClose+nCooldown > 0 {
		logx.Infof("[expire] EXPIRED=%d CLOSED=%d cooldown=%d (buffer=%dm cooldown=%dm)",
			nExpire, nClose, nCooldown, bufferMinutes, cooldownMinutes)
	}
}
