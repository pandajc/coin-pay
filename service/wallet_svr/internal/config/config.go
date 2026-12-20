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

	// Kafka（发 cpay.wallet.address.created；布隆增量消费方=chain_svr，P2 接入）
	MQ struct {
		Brokers []string
	}

	// 地址池自动补给（父/子两级派生）：
	// 定时检查 FREE 可用地址数量，≤ MinAvailable 触发 sign_svr 批量生成父地址，
	// wallet 本地公钥侧派生子地址入池。全部可配置：
	Derive struct {
		CheckIntervalMs   int64   `json:",default=60000"`  // 检查周期：本地 1 分钟（生产可拉长）
		MinAvailable      int64   `json:",default=5"`      // FREE ≤ 阈值触发生成
		ParentBatchSize   int64   `json:",default=2"`      // 每次批量申请父地址数量
		ChildrenPerParent int64   `json:",default=5"`      // 每个父地址派生子地址数量（生产可上千）
		Chains            []int64 `json:",optional"`       // 参与补给的链；空 = [31337]
	}
}
