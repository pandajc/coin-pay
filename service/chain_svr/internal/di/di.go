// Package di chain_svr 依赖注入（kessoku 编译期装配，唯一 DI 入口）。
//
//go:generate go tool kessoku $GOFILE
package di

import (
	"context"

	"github.com/mazrean/kessoku"

	"coin-pay/common/chain"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/chain_svr/internal/config"
	"coin-pay/service/chain_svr/internal/deps"
	"coin-pay/service/chain_svr/internal/svc"
	"coin-pay/service/sign_svr/sign_client"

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
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewRepos),
	kessoku.Provide(NewSigner),
	kessoku.Provide(NewBroker),
	kessoku.Async(kessoku.Provide(NewChain)),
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

func NewSigner(c config.Config) sign_client.Sign {
	return sign_client.NewSign(zrpc.MustNewClient(c.SignRpc, zrpc.WithNonBlock()))
}

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func NewChain(ctx context.Context, c config.Config) (*chain.Client, error) {
	if c.Chain.RpcURL == "" {
		return nil, nil // 未配置链 = 扫链/归集关闭
	}
	cl, err := chain.Dial(ctx, c.Chain.RpcURL)
	if err != nil {
		logx.Must(err)
	}
	return cl, nil
}

func assembleDeps(s sign_client.Sign, b *mq.Broker, cl *chain.Client, q *query.Query, repos *repo.Repos) *deps.Deps {
	return &deps.Deps{Query: q, Repos: repos, Signer: s, Broker: b, Chain: cl}
}
