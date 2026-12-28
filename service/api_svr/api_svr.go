// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"coin-pay/common/secret"
	"coin-pay/service/api_svr/internal/config"
	"coin-pay/service/api_svr/internal/di"
	"coin-pay/service/api_svr/internal/handler"

	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "etc/api_svr.yaml", "the config file")

func main() {
	flag.Parse()

	// 敏感配置 .env / 环境变量注入（env 覆盖 yaml dev 默认值）：SECRET_ENC_KEY（api_secret KEK）
	secret.LoadDotEnv(".env", "service/api_svr/.env", "../../.env")

	var c config.Config
	conf.MustLoad(*configFile, &c)
	if v := os.Getenv("SECRET_ENC_KEY"); v != "" {
		c.SecretEncKey = v
	}

	opts := []rest.RunOption{}
	if len(c.CorsOrigins) > 0 {
		opts = append(opts, rest.WithCors(c.CorsOrigins...))
	}

	server := rest.MustNewServer(c.RestConf, opts...)
	defer server.Stop()

	svcCtx, err := di.NewServiceContext(context.Background(), c)
	d, dErr := di.NewDeps(context.Background(), c, svcCtx.DB)
	if dErr != nil {
		panic(dErr)
	}
	if err != nil {
		logx.Errorf("init service context: %v", err)
		return
	}
	handler.RegisterHandlers(server, svcCtx, d)

	fmt.Printf("Starting server at %s:%d...\n", c.Host, c.Port)
	server.Start()
}
