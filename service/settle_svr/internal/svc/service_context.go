package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"context"
	"log"

	"coin-pay/common/dao/query"
	"coin-pay/service/settle_svr/internal/config"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config

	DB    *gorm.DB     // 对账/批次查询
	Query *query.Query // gorm gen DAO
}

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("settle_svr connect cpay_db: %v", err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

func assembleServiceContext(c config.Config, db *gorm.DB, q *query.Query) *ServiceContext {
	return &ServiceContext{Config: c, DB: db, Query: q}
}
