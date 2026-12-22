package main

import (
	"context"
	"flag"
	"fmt"

	"coin-pay/service/order_svr/internal/config"
	"coin-pay/service/order_svr/internal/cron"
	"coin-pay/service/order_svr/internal/di"
	"coin-pay/service/order_svr/internal/logic"
	"coin-pay/service/order_svr/internal/mqconsumer"
	"coin-pay/service/order_svr/internal/server"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/order_svr.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx, err := di.NewServiceContext(context.Background(), c)
	if err != nil {
		logx.Errorf("init service context: %v", err)
		return
	}

	orderQuery := di.NewQuery(svcCtx.DB)
	orderRepos := di.NewRepos(svcCtx.DB, orderQuery)
	orderDeps := di.NewDeps(context.Background(), c, orderQuery, orderRepos)
	logic.InitDeps(orderDeps)

	cronCtx, cronCancel := context.WithCancel(context.Background())
	defer cronCancel()
	go cron.Start(cronCtx, svcCtx, orderDeps) // 过期扫描/缓冲期关单

	// MQ 消费：payment.confirmed → 支付单状态机推进（chain_svr 扫链判定后发事件）
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if err := mqconsumer.New(svcCtx, orderDeps).Start(ctx, logic.Broker()); err != nil {
			logx.Errorf("payment.confirmed consumer exit: %v", err)
		}
	}()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		order.RegisterOrderServer(grpcServer, server.NewOrderServer(svcCtx, orderDeps))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
