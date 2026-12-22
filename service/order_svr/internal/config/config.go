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

	// Kafka（mock 确认后发 payment.confirmed 用）
	MQ struct {
		Brokers []string
	}

	// 支付窗口默认值（分钟），td_v3 §8.1；订单级可覆盖
	PayWindowMinutes int64 `json:",default=30"`

	// 扫链缓冲（分钟）：EXPIRED → CLOSED 的关单阈值（cron 用，td_v3 §0.2）
	ScanBufferMinutes int64 `json:",default=30"`

	// 地址复用冷却（分钟）：订单终态（CLOSED/CANCELED）后地址回 FREE 的冷却时长。
	// 与扫链缓冲独立两配置（td_v3 修订 #17）：生产设几天，本地 5min 便于观察
	AddrReuseCooldownMinutes int64 `json:",default=30"`

	// 过期扫描间隔（毫秒）
	ScanIntervalMs int64 `json:",default=10000"`

	// —— 开发期 mock：假装链上确认（td_v3 真实实现为 chain_svr 扫链）——
	// 建单成功后延迟 MockConfirmAfterSeconds 秒自动 CONFIRMED 并发 payment.confirmed（goroutine，不阻塞下单）
	MockChain               bool  `json:",default=true"`
	MockConfirmAfterSeconds int64 `json:",default=5"`
}
