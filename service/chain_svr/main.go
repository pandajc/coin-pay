// chain_svr：链监听 + 归集执行 worker（纯 worker，不监听端口；编号预留 :8085）
// 职责（td_v3 §4.2/§4.7 + 2026-12-21 架构调整）：
//
//	扫链：轮询 ERC20 Transfer → 命中本系统地址 → 判定（确认/复活/异常分级）
//	  → 落 tx_receipt_tab（幂等 tx_hash）→ Kafka payment.confirmed（order_svr 状态机 /
//	    wallet_svr 记账 / callback_svr 回调）；processed=0 补发兜底
//	归集：定期轮 → 加油 → allowance 预检 + approve → batchSweepToken(batchId 防重)
//	  → sweep_tx_tab 记链上交易 → Kafka sweep.batch.confirmed（wallet_svr 推地址+记账）
//	消费 wallet.address.created 同步布隆并确认地址批次（P2 布隆落地后接）
package main

import (
	"context"
	"flag"

	"coin-pay/service/chain_svr/internal/config"
	"coin-pay/service/chain_svr/internal/cron"
	"coin-pay/service/chain_svr/internal/di"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
)

var configFile = flag.String("f", "etc/chain_svr.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	logx.Must(logx.SetUp(c.Log))

	svcCtx, err := di.NewServiceContext(context.Background(), c)
	if err != nil {
		logx.Errorf("init service context: %v", err)
		return
	}
	d, err := di.NewDeps(context.Background(), c)
	if err != nil {
		logx.Errorf("init deps: %v", err)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cron.Start(ctx, svcCtx, d)

	logx.Info("chain_svr worker started")
	select {} // worker 常驻
}
