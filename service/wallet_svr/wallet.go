package main

import (
	"context"
	"flag"
	"fmt"

	"coin-pay/service/wallet_svr/internal/config"
	"coin-pay/service/wallet_svr/internal/cron"
	"coin-pay/service/wallet_svr/internal/di"
	"coin-pay/service/wallet_svr/internal/logic"
	"coin-pay/service/wallet_svr/internal/server"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/wallet_svr.yaml", "the config file")

func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)
	svcCtx, err := di.NewServiceContext(context.Background(), c)
	if err != nil {
		logx.Errorf("init service context: %v", err)
		return
	}
	query := di.NewQuery(svcCtx.DB)
	repos := di.NewRepos(svcCtx.DB, query)
	d := di.NewDeps(c, svcCtx.DB, query, repos)
	logic.InitDeps(d)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go cron.Start(ctx, svcCtx, d) // 定时任务（地址补给/结算批次/释放/兜底/账本消费）

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		wallet.RegisterWalletServer(grpcServer, server.NewWalletServer(svcCtx, d))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
