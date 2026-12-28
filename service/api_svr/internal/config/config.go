// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	rest.RestConf

	// order-svr（zrpc 直连模式，无 etcd）
	OrderRpc zrpc.RpcClientConf

	// wallet-svr（直连：token 列表/余额查询转发）
	WalletRpc zrpc.RpcClientConf

	// 本机开发库（网关库），见 etc/api_svr.yaml
	PostgresDSN string `json:",optional"`

	// admin 接口鉴权（X-Admin-Key，仅内网/白名单）
	AdminApiKey string `json:",default=cpay-admin-key"`

	// CORS 白名单（frontend_svr / merchant_app 源）
	CorsOrigins []string `json:",optional"`

	// api_secret AES-256-GCM 解密 key（与 sign_svr SecretEncKey 同源；生产 KMS）
	SecretEncKey string `json:",optional"`

	// nonce 防重放 Redis
	Redis redis.RedisConf `json:",optional"`

	// 收银台访问凭证密钥（空 = 不校验 t 参数，本地开发友好）
	CashierSecret string `json:",optional"`

	// 收银台入口地址（建单响应 cashier_url 拼接用；配置了 CashierSecret 时自动附 ?t= 凭证）
	CashierBaseUrl string `json:",default=http://localhost:8088"`
}
