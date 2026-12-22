// Package deps api_svr 业务依赖载体（di 构造，logic 结构体注入）。
package deps

import (
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/secret"
	orderclient "coin-pay/service/order_svr/order_client"
	walletclient "coin-pay/service/wallet_svr/wallet_client"

	"github.com/zeromicro/go-zero/rest"
)

type Deps struct {
	Query     *query.Query
	Repos     *repo.Repos
	Order     orderclient.Order
	Wallet    walletclient.Wallet
	HmacAuth  rest.Middleware
	AdminAuth rest.Middleware
	SecretBox *secret.Box
}

func New(query *query.Query, repos *repo.Repos, order orderclient.Order,
	wallet walletclient.Wallet, hmac rest.Middleware, admin rest.Middleware, box *secret.Box) *Deps {
	return &Deps{
		Query: query, Repos: repos, Order: order, Wallet: wallet,
		HmacAuth: hmac, AdminAuth: admin, SecretBox: box,
	}
}
