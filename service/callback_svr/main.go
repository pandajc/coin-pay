// callback_svr：回调投递 worker（td_v3 §7.2）
// 消费 Kafka payment.confirmed → callback_log_tab（幂等）→ 首投 goroutine 立即投递（消费解耦）
//
//	→ 2xx SUCCESS / 失败退避（next_retry_at 间隔表）/ 票满调度退避 / 商家熔断 / 死信 DEAD
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"coin-pay/common/mq"
	"coin-pay/common/secret"
	"coin-pay/service/callback_svr/internal/config"
	"coin-pay/service/callback_svr/internal/deliver"
	"coin-pay/service/callback_svr/internal/di"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
)

var configFile = flag.String("f", "etc/callback_svr.yaml", "the config file")

func main() {
	flag.Parse()

	// 敏感配置 .env / 环境变量注入（env 覆盖 yaml dev 默认值）：SECRET_ENC_KEY（api_secret KEK）
	secret.LoadDotEnv(".env", "service/callback_svr/.env", "../../.env")

	var c config.Config
	conf.MustLoad(*configFile, &c)
	if v := os.Getenv("SECRET_ENC_KEY"); v != "" {
		c.SecretEncKey = v
	}
	if c.Log.Level != "" || c.Log.Encoding != "" {
		logx.MustSetup(c.Log)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svcCtx, err := di.NewServiceContext(context.Background(), c)
	if err != nil {
		panic(err)
	}
	dep := di.NewDeps(context.Background(), c, svcCtx.DB)
	if err != nil {
		logx.Errorf("init service context: %v", err)
		return
	}
	d := deliver.New(svcCtx, dep)

	// 启动恢复：崩溃遗留在 DELIVERING 的行放回队列，再立即驱动一轮未完成的 PENDING/FAILED（td_v3 §9.7）
	if n, err := d.ResetStaleDelivering(ctx); err != nil {
		logx.Errorf("recovery reset DELIVERING: %v", err)
	} else if n > 0 {
		logx.Infof("recovery: reset %d stale DELIVERING rows", n)
	}
	if n, err := d.Tick(ctx); err == nil {
		logx.Infof("recovery: drove %d deliveries", n)
	} else {
		logx.Errorf("recovery scan: %v", err)
	}

	// 重试/兜底派发器（到期扫描 + 两轮票闸派发 + 调度退避）
	go func() {
		interval := time.Duration(c.ScanIntervalMs) * time.Millisecond
		if interval <= 0 {
			interval = time.Second
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n, err := d.Tick(ctx)
				if err != nil {
					logx.Errorf("retry scan: %v", err)
				} else if n > 0 {
					logx.Infof("retry scan delivered %d", n)
				}
			}
		}
	}()

	fmt.Printf("callback_svr consuming %s (brokers=%v)...\n", mq.TopicPaymentConfirmed, c.MQ.Brokers)
	// 先 EnsureTopics：消费主题不存在时 consumer group 空转不 Join（与 wallet_svr ledger 同因）
	if err := dep.Broker.EnsureTopics(mq.TopicPaymentConfirmed); err != nil {
		logx.Errorf("ensure topics: %v", err)
	}
	// 阻塞消费（at-least-once：handler 成功才 commit）
	if err := dep.Broker.Subscribe(ctx, mq.TopicPaymentConfirmed, "callback-svr", d.HandleEvent); err != nil {
		logx.Errorf("subscribe: %v", err)
	}
}
