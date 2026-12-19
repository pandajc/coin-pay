// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package svc

import (
	"log"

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

func NewServiceContext(c config.Config) *ServiceContext {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("api_svr connect cpay_db: %v", err)
	}
	q := query.Use(db)

	return &ServiceContext{
		Config:    c,
		Order:     orderclient.NewOrder(zrpc.MustNewClient(c.OrderRpc)),
		Query:     q,
		HmacAuth:  middleware.NewHmacAuthMiddleware(q).Handle,
		AdminAuth: middleware.NewAdminAuthMiddleware(c.AdminApiKey).Handle,
	}
}
