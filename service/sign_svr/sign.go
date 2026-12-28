package main

import (
	"flag"
	"fmt"
	"os"

	"coin-pay/common/secret"
	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/di"
	"coin-pay/service/sign_svr/internal/server"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var configFile = flag.String("f", "etc/sign_svr.yaml", "the config file")

func main() {
	flag.Parse()

	// 敏感配置从 .env / 环境变量注入（私钥不入 git 跟踪的 yaml，见 .env.example）：
	// SIGN_WALLET_IMPORT_<REF>（NewKeystore 消费）、SIGN_SECRET_ENC_KEY（KEK 覆盖 yaml）
	secret.LoadDotEnv(".env", "service/sign_svr/.env", "../../.env")

	var c config.Config
	conf.MustLoad(*configFile, &c)
	if v := os.Getenv("SIGN_SECRET_ENC_KEY"); v != "" {
		c.SecretEncKey = v
	}
	svcCtx := di.NewServiceContext(c)
	defer svcCtx.Keys.Close()

	s := zrpc.MustNewServer(c.RpcServerConf, func(grpcServer *grpc.Server) {
		sign.RegisterSignServer(grpcServer, server.NewSignServer(svcCtx))

		if c.Mode == service.DevMode || c.Mode == service.TestMode {
			reflection.Register(grpcServer)
		}
	})
	defer s.Stop()

	fmt.Printf("Starting rpc server at %s...\n", c.ListenOn)
	s.Start()
}
