// chain_svr 定时任务：扫链 + 定期归集（全部自动，无人工介入）
package cron

import (
	"context"
	"time"

	"coin-pay/service/chain_svr/internal/deps"
	"coin-pay/service/chain_svr/internal/scan"
	"coin-pay/service/chain_svr/internal/svc"
	"coin-pay/service/chain_svr/internal/sweep"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	sc := scan.New(svcCtx, d.Query, d.Repos, d.Broker, d.Chain)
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
}
