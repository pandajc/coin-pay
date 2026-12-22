package config

import (
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	// 本机开发库（网关库），见 etc/wallet_svr.yaml
	PostgresDSN string `json:",optional"`

	// sign_svr 直连（内网，私钥永不出 sign_svr）
	SignRpc zrpc.RpcClientConf

	// Kafka（发 wallet.address.created / payment.confirmed）
	MQ struct {
		Brokers []string
	}

	// 地址池自动补给（父/子两级派生，派生全部收归 sign_svr）：
	Derive struct {
		CheckIntervalMs   int64   `json:",default=60000"` // 检查周期：本地 1 分钟（生产可拉长）
		MinAvailable      int64   `json:",default=5"`     // FREE ≤ 阈值触发生成
		ParentBatchSize   int64   `json:",default=2"`     // 每次批量申请父地址数量
		ChildrenPerParent int64   `json:",default=5"`     // 每个父地址派生子地址数量（生产可上千）
		Chains            []int64 `json:",optional"`      // 参与补给的链；空 = [31337]
	}

	// 注：扫链与归集已迁 chain_svr（2026-12-21 架构调整）；wallet_svr 纯地址域 + 账本
}
