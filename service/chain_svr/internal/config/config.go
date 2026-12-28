package config

import (
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	Name string
	Log  logx.LogConf `json:",optional"`

	// 本机开发库（网关库）
	PostgresDSN string `json:",optional"`

	// Kafka（发 payment.confirmed / sweep.batch.*；消费 wallet.address.created，P2 布隆）
	MQ struct {
		Brokers []string
	}

	// sign_svr 直连（归集交易签名：deposit 子地址 approve/直转、平台钱包、operator）
	SignRpc zrpc.RpcClientConf

	// EVM 链连接
	Chain struct {
		RpcURL         string   `json:",optional"` // 空 = 扫链/归集关闭
		ChainID        int64    `json:",default=31337"`
		Confirmations  int64    `json:",default=1"`
		BatchSweepAddr string   `json:",optional"` // BatchSweep 合约（空 = 归集退化单笔直转）
		TokenAddrs     []string `json:",optional"` // 监听的 ERC20
	}

	// 扫链（checkpoint 存 chain_checkpoint_tab）
	Scan struct {
		IntervalMs     int64 `json:",default=3000"`
		StartBlock     int64 `json:",default=0"`
		MaxRangeBlocks int64 `json:",default=5000"`
	}

	// 定期归集（td_v3 §4.7）
	Sweep struct {
		IntervalMs           int64  `json:",default=10000"`
		VaultMinAmount       string `json:",default=0"`                 // 段2 阈值（0=关闭）
		FuelPerAddr          string `json:",default=10000000000000000"` // 每地址加油量
		FuelMinNative        string `json:",default=1000000000000000"`  // 低于此值才加油
		ReuseCooldownMinutes int64  `json:",default=5"`                 // 归集完成→可复用冷却
	}

	// 退款执行（晚付异常订单原路退款；wallet:refund 固定出金钱包，扫链按 from 识别）
	Refund struct {
		IntervalMs int64 `json:",default=10000"` // 执行轮询间隔
	}

	// 地址余额快照（td_v3 §4.5：eth_call native/balanceOf 定期刷新 address_pool_tab，
	// 供复用保险（绑定前余额=0）/释放校验/异常资金发现。chain_svr 是唯一有链客户端方）
	Snapshot struct {
		IntervalMs int64 `json:",default=60000"` // 快照轮询间隔
		BatchSize  int64 `json:",default=200"`   // 每轮采样地址数（按 last_balance_at 轮转全池）
	}
}
