// Package deps chain_svr 业务依赖（di 构造后注入 scan/sweep worker）。
package deps

import (
	"coin-pay/common/chain"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/sign_svr/sign_client"
)

type Deps struct {
	Query  *query.Query
	Repos  *repo.Repos
	Signer sign_client.Sign // sign_svr（归集交易签名）
	Broker *mq.Broker       // Kafka（payment.confirmed / sweep.batch.confirmed）
	Chain  *chain.Client    // EVM RPC
}
