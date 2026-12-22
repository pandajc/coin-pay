// Package di settle_svr 依赖注入（kessoku 编译期装配，唯一 DI 入口）。
//
//go:generate go tool kessoku $GOFILE
package di

import (
	"context"

	"github.com/mazrean/kessoku"

	"coin-pay/common/chain"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/service/settle_svr/internal/config"
	"coin-pay/service/settle_svr/internal/deps"
	"coin-pay/service/settle_svr/internal/svc"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/wallet_client"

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
	kessoku.Async(kessoku.Provide(NewSigner)),
	kessoku.Async(kessoku.Provide(NewWallet)),
	kessoku.Async(kessoku.Provide(NewChain)),
	kessoku.Provide(buildDeps),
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

func NewSigner(c config.Config) sign_client.Sign {
	return sign_client.NewSign(zrpc.MustNewClient(c.SignRpc, zrpc.WithNonBlock()))
}

func NewWallet(c config.Config) wallet_client.Wallet {
	return wallet_client.NewWallet(zrpc.MustNewClient(c.WalletRpc, zrpc.WithNonBlock()))
}

func NewChain(ctx context.Context, c config.Config) (*chain.Client, error) {
	if c.Chain.RpcURL == "" {
		return nil, nil
	}
	cl, err := chain.Dial(ctx, c.Chain.RpcURL)
	if err != nil {
		logx.Must(err)
	}
	return cl, nil
}

func buildDeps(ctx context.Context, c config.Config, db *gorm.DB, q *query.Query, repos *repo.Repos,
	s sign_client.Sign, w wallet_client.Wallet, cl *chain.Client) *deps.Deps {
	return &deps.Deps{Query: q, Repos: repos, Signer: s, Wallet: w, Chain: cl}
}
