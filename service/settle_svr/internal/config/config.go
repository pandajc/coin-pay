package config

import (
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	// 本机开发库（网关库），见 etc/settle_svr.yaml
	PostgresDSN string `json:",optional"`
}
