package config

import (
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	// wallet-svr（zrpc 直连模式，无 etcd）
	WalletRpc zrpc.RpcClientConf

	// 本机开发库（网关库），见 etc/order.yaml
	PostgresDSN string `json:",optional"`

	// 支付窗口默认值（分钟），td_v3 §8.1；订单级可覆盖
	PayWindowMinutes int64 `json:",default=30"`

	// 扫链缓冲（分钟）：EXPIRED → CLOSED 的关单阈值（cron 用，td_v3 §0.2）
	ScanBufferMinutes int64 `json:",default=30"`
}
