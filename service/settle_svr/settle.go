package main

import (
	"context"
	"flag"
	"fmt"

	"coin-pay/service/settle_svr/internal/config"
	"coin-pay/service/settle_svr/internal/cron"
	"coin-pay/service/settle_svr/internal/di"
	"coin-pay/service/settle_svr/internal/server"
	"coin-pay/service/settle_svr/settle"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/settle_svr.yaml", "the config file")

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
	d, err := di.NewDeps(context.Background(), c, svcCtx.DB, query, repos)
	if err != nil {
		logx.Errorf("init deps: %v", err)
		return
	}

	cronCtx, cronCancel := context.WithCancel(context.Background())
	defer cronCancel()
	go cron.Start(cronCtx, svcCtx, d) // 打款执行 + 每日对账

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		settle.RegisterSettleServer(grpcServer, server.NewSettleServer(svcCtx, d))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
