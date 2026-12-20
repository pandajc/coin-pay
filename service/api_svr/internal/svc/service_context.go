// Code scaffolded by goctl. Safe to edit.
// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI，go generate 生成 NewServiceContext）
package svc

import (
	"context"

	"coin-pay/common/dao/query"
	"coin-pay/service/api_svr/internal/config"
	"coin-pay/service/api_svr/internal/middleware"
	orderclient "coin-pay/service/order_svr/order_client"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config    config.Config
	Order     orderclient.Order // order-svr（zrpc 直连）
	Query     *query.Query      // gorm gen DAO（admin 商家配置 / 异常资金查询）
	HmacAuth  rest.Middleware
	AdminAuth rest.Middleware
}

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

// assembleServiceContext 最终组装（kessoku 注入各依赖；config.Config 为生成函数入参）
func assembleServiceContext(c config.Config, order orderclient.Order, q *query.Query, auth *AuthMiddlewares) *ServiceContext {
	return &ServiceContext{
		Config:    c,
		Order:     order,
		Query:     q,
		HmacAuth:  auth.Hmac,
		AdminAuth: auth.Admin,
	}
}

func NewOrderClient(c config.Config) orderclient.Order {
	return orderclient.NewOrder(zrpc.MustNewClient(c.OrderRpc))
}

func NewHmacAuth(q *query.Query) rest.Middleware {
	return rest.Middleware(middleware.NewHmacAuthMiddleware(q).Handle)
}

func NewAdminAuth(c config.Config) rest.Middleware {
	return middleware.NewAdminAuthMiddleware(c.AdminApiKey).Handle
}

// AuthMiddlewares 鉴权中间件组（kessoku 同类型多 provider 冲突，故合并提供）
type AuthMiddlewares struct {
	Hmac  rest.Middleware
	Admin rest.Middleware
}

func NewAuthMiddlewares(q *query.Query, c config.Config) *AuthMiddlewares {
	return &AuthMiddlewares{
		Hmac:  rest.Middleware(middleware.NewHmacAuthMiddleware(q).Handle),
		Admin: rest.Middleware(middleware.NewAdminAuthMiddleware(c.AdminApiKey).Handle),
	}
}
