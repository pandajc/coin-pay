// Package deps order_svr 业务依赖（di 构造，logic 包 InitDeps 注入）。
package deps

import (
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	walletclient "coin-pay/service/wallet_svr/wallet_client"
)

type Deps struct {
	Query  *query.Query
	Repos  *repo.Repos
	Wallet walletclient.Wallet // wallet-svr（地址申请）
	Broker *mq.Broker          // Kafka（mock 确认事件，MockChain=true 时使用）
}
