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

	// api_secret AES-256-GCM 解密 key（与 api_svr/sign_svr 共用；生产走 KMS）
	SecretEncKey string `json:",optional"`
}
