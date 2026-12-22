// Package di wallet_svr 依赖注入（kessoku 编译期装配，唯一 DI 入口）。
// ServiceContext = 全局资源（Config/DB/Query/Repos）；业务依赖（Signer/Broker/Deriver）经 Deps 注入。
//
//go:generate go tool kessoku $GOFILE
package di

import (
	"context"

	"github.com/mazrean/kessoku"

	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/internal/config"
	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/derive"
	"coin-pay/service/wallet_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(svc.NewServiceContext),
)

var _ = kessoku.Inject[*deps.Deps](
	"NewDeps",
	kessoku.Provide(NewSigner),
	kessoku.Provide(NewBroker),
	kessoku.Provide(NewDeriver),
	kessoku.Provide(buildDeps),
)

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		logx.Must(err) // DB 连不上直接终止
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

func NewDeriver(c config.Config, q *query.Query, s sign_client.Sign, b *mq.Broker) *derive.Deriver {
	return derive.New(c, q, s, b)
}

func buildDeps(c config.Config, db *gorm.DB, q *query.Query, repos *repo.Repos,
	s sign_client.Sign, b *mq.Broker, d *derive.Deriver) *deps.Deps {
	return &deps.Deps{Query: q, Repos: repos, Signer: s, Broker: b, Deriver: d}
}
