// Package di api_svr 依赖注入（kessoku 编译期装配，唯一 DI 入口）。
//
//go:generate go tool kessoku $GOFILE
package di

import (
	"context"

	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/secret"
	"coin-pay/service/api_svr/internal/config"
	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/middleware"
	"coin-pay/service/api_svr/internal/svc"
	orderclient "coin-pay/service/order_svr/order_client"
	walletclient "coin-pay/service/wallet_svr/wallet_client"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// ---- ServiceContext（全局资源：Config/DB/Redis）----

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		logx.Must(err) // DB 连不上直接终止
	}
	return db, nil
}

func NewRedis(c config.Config) *redis.Redis {
	if c.Redis.Host == "" {
		return nil // 未配置 = nonce 防重放降级（仅验签）
	}
	return redis.MustNewRedis(c.Redis)
}

// ---- Deps（业务依赖：logic 结构体注入）----

func NewQuery(db *gorm.DB) *query.Query { return query.Use(db) }

func NewRepos(db *gorm.DB, q *query.Query) *repo.Repos { return repo.New(db, q) }

func NewOrderClient(c config.Config) orderclient.Order {
	return orderclient.NewOrder(zrpc.MustNewClient(c.OrderRpc))
}

func NewWalletClient(c config.Config) walletclient.Wallet {
	return walletclient.NewWallet(zrpc.MustNewClient(c.WalletRpc, zrpc.WithNonBlock()))
}

func NewSecretBox(c config.Config) *secret.Box {
	box, err := secret.New(c.SecretEncKey)
	if err != nil {
		logx.Must(err)
	}
	return box
}

type hmacQueryer struct {
	q *query.Query
}

func (h hmacQueryer) MerchantByKey(ctx context.Context, key string) (int64, string, string, int16, error) {
	mt, err := h.q.MerchantTab.WithContext(ctx).
		Where(h.q.MerchantTab.APIKey.Eq(key)).First()
	if err != nil {
		return 0, "", "", 0, err
	}
	return mt.ID, mt.APISecretEnc, mt.PrevAPISecretEnc, mt.Status, nil
}

func NewHmacAuth(q *query.Query, c config.Config) (rest.Middleware, error) {
	var rds *redis.Redis
	if c.Redis.Host != "" {
		rds = redis.MustNewRedis(c.Redis)
	}
	box, err := secret.New(c.SecretEncKey)
	if err != nil {
		return nil, err
	}
	return middleware.NewHmacAuth(hmacQueryer{q: q}, rds, box, 300).Handle, nil
}

func NewAdminAuth(c config.Config) (rest.Middleware, error) {
	return middleware.NewAdminAuthMiddleware(c.AdminApiKey).Handle, nil
}

// AuthMiddlewares 鉴权中间件组（kessoku 同类型多 provider 冲突，合并提供）
type AuthMiddlewares struct {
	Hmac  rest.Middleware
	Admin rest.Middleware
}

func NewAuthMiddlewares(q *query.Query, c config.Config) (*AuthMiddlewares, error) {
	h, err := NewHmacAuth(q, c)
	if err != nil {
		return nil, err
	}
	a, err := NewAdminAuth(c)
	if err != nil {
		return nil, err
	}
	return &AuthMiddlewares{Hmac: h, Admin: a}, nil
}

func assembleDeps(q *query.Query, repos *repo.Repos, order orderclient.Order,
	wallet walletclient.Wallet, auth *AuthMiddlewares, box *secret.Box) *deps.Deps {
	return deps.New(q, repos, order, wallet, auth.Hmac, auth.Admin, box)
}

// assembleServiceContext 全局资源装配（svc.NewServiceContext 参与 kessoku 注入，
// kessoku 会以它为 provider —— 此函数仅为 provider 引用对齐保留）
var _ = svc.NewServiceContext
