// Package di order_svr 依赖注入（kessoku 编译期装配，唯一 DI 入口）。
//
//go:generate go tool kessoku $GOFILE
package di

import (
	"context"

	"github.com/mazrean/kessoku"

	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/order_svr/internal/config"
	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"
	walletclient "coin-pay/service/wallet_svr/wallet_client"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewRepos),
	kessoku.Provide(svc.NewServiceContext),
)

var _ = kessoku.Inject[*deps.Deps](
	"NewDeps",
	kessoku.Async(kessoku.Provide(NewWallet)),
	kessoku.Provide(NewBroker),
	kessoku.Provide(assembleDeps),
)

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		logx.Must(err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query { return query.Use(db) }

func NewRepos(db *gorm.DB, q *query.Query) *repo.Repos { return repo.New(db, q) }

func NewWallet(c config.Config) walletclient.Wallet {
	return walletclient.NewWallet(zrpc.MustNewClient(c.WalletRpc, zrpc.WithNonBlock()))
}

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func assembleDeps(w walletclient.Wallet, b *mq.Broker, query *query.Query, repos *repo.Repos) *deps.Deps {
	return &deps.Deps{Wallet: w, Broker: b, Query: query, Repos: repos}
}
