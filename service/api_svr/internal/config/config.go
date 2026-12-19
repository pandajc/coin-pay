// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	rest.RestConf

	// order-svr（zrpc 直连模式，无 etcd）
	OrderRpc zrpc.RpcClientConf

	// 本机开发库（网关库），见 etc/api_svr.yaml
	PostgresDSN string `json:",optional"`

	// admin 接口鉴权（X-Admin-Key，仅内网/白名单）
	AdminApiKey string `json:",default=cpay-admin-key"`

	// CORS 白名单（frontend_svr / merchant_app 源）
	CorsOrigins []string `json:",optional"`
}
