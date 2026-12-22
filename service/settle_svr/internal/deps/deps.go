// Package deps settle_svr 业务依赖（di 构造后注入 payout worker）。
package deps

import (
	"coin-pay/common/chain"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/wallet_client"
)

type Deps struct {
	Query  *query.Query
	Repos  *repo.Repos
	Signer sign_client.Sign
	Wallet wallet_client.Wallet
	Chain  *chain.Client
}
