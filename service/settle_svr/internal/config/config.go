package config

import (
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	// 本机开发库（网关库），见 etc/settle_svr.yaml
	PostgresDSN string `json:",optional"`

	// sign_svr 直连（冷钱包打款签名）
	SignRpc zrpc.RpcClientConf

	// wallet_svr 直连（RecordSettleOut 记账回写）
	WalletRpc zrpc.RpcClientConf

	// EVM 链（打款广播；空 = 打款关闭）
	Chain struct {
		RpcURL  string `json:",optional"`
		ChainID int64  `json:",default=31337"`
	}

	// 结算
	Settle struct {
		IntervalMs       int64 `json:",default=15000"` // 打款轮询周期
		ReconcileMinutes int64 `json:",default=1440"`  // 对账周期（生产每日；本地可调短）
	}
}
