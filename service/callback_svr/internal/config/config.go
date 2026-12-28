package config

import (
	"github.com/zeromicro/go-zero/core/logx"
)

type Config struct {
	Name string
	Log  logx.LogConf `json:",optional"`

	// 本机开发库（网关库），见 etc/callback_svr.yaml
	PostgresDSN string `json:",optional"`

	// Kafka
	MQ struct {
		Brokers []string
	}

	// 投递 HTTP 客户端超时（毫秒）
	HTTPTimeoutMs int64 `json:",default=5000"`
	// 回调重试间隔序列（秒，微信支付式固定表）：第 N 次重试等待
	// intervals[min(N-1, len-1)]；尝试次数超过序列长度 → DEAD（td_optimization 反馈）
	RetryIntervals []int64 `json:",optional"`
	// 重试/恢复扫描间隔（毫秒）
	ScanIntervalMs int64 `json:",default=1000"`

	// ---- 投递准入（deliver/gate.go，hook.md 方案：限流 → 商家信号量 → 全局池 → 溢出）----
	// 全局共享池：全服务同时在飞请求的硬上限（每张在飞请求必持一张全局票）
	DeliverConcurrency int `json:",default=32"`
	// 商家默认限流（令牌桶 req/s + burst；merchant_tab.cb_rate_limit/cb_rate_burst 可按商家覆盖，0=用本默认）
	MerchantRateLimit float64 `json:",default=20"`
	MerchantRateBurst int     `json:",default=10"`
	// 商家默认并发信号量上限（merchant_tab.cb_max_concurrency 覆盖；DB/yaml 皆 0 时钳到 1）
	MerchantMaxConcurrency int `json:",default=10"`
	// 商家默认溢出并发上限：信号量满后的受控借用额度（merchant_tab.cb_max_overflow 覆盖）
	MerchantMaxOverflow int64 `json:",default=3"`
	// 商家配置刷新周期（秒）：merchant_tab cb_* 列变更 ≤ 此周期热生效
	MerchantCfgRefreshSec int64 `json:",default=30"`
	// 限流/信号量/溢出拒绝后的调度退避（毫秒）：本服务容量问题不计 attempt、
	// 不烧商家退避表，±20% jitter
	OffloadDelayMs int64 `json:",default=5000"`
	// DELIVERING 孤儿判定（秒，须 >HTTP 超时）：多实例下不重置别的实例正在投的行
	DeliverStalenessSec int64 `json:",default=30"`

	// ---- 溢出策略（全局；商家信号量满时的受控借用）----
	// false = 纯隔离模式：商家满直接拒绝（调度退避），不溢出
	OverflowEnable bool `json:",default=true"`
	// 全局占用比例阈值（0~1）：常规通路不受限，超过则禁止新溢出
	OverflowHighWater float64 `json:",default=0.7"`
	// 同时溢出的商家数上限：资源分给多家，防单家吃满溢出额度
	MaxOverflowMerchants int64 `json:",default=10"`

	// ---- 商家熔断默认参数（内存态，breaker 包；merchant_tab.cb_breaker_* 可按商家覆盖，
	//      负数阈值=该商家禁用熔断）----
	// 连续可重试失败（超时/5xx/429）达阈值跳闸；冷却逐次翻倍封顶；成功一键闭合
	BreakerFailThreshold int   `json:",default=5"`
	BreakerBasePauseSec  int64 `json:",default=60"`
	BreakerMaxPauseSec   int64 `json:",default=1800"`

	// api_secret AES-256-GCM 解密 key（与 api_svr/sign_svr 共用；生产走 KMS）
	SecretEncKey string `json:",optional"`
}
