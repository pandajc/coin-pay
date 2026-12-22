package mq

import "strings"

// 标准 Topic 常量（td_v3 §4.3）：一律 cpay. 开头（与 Redis key cpay: 前缀同规范）
const (
	TopicPaymentConfirmed  = "cpay.payment.confirmed"      // chain-svr → callback-svr / wallet-svr(ledger)
	TopicWalletAddrCreated = "cpay.wallet.address.created" // wallet-svr → chain-svr（布隆增量）
	TopicSweepRequest      = "cpay.sweep.request"          // wallet-svr 归集轮内部分发
	TopicSettlementBatch   = "cpay.settlement.batch"       // wallet-svr(ledger) → settle-svr
)

const topicPrefix = "cpay."

// TopicName 归一化主题名：强制 cpay. 前缀。
// Publish/Subscribe/PublishDelay 统一走这里，业务代码传短名或全名均可，最终落库/投递一定带前缀。
func TopicName(name string) string {
	if strings.HasPrefix(name, topicPrefix) {
		return name
	}
	return topicPrefix + name
}
