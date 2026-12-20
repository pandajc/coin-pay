package svc

import (
	"log"

	"coin-pay/common/dao/query"
	"coin-pay/service/wallet_svr/internal/config"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config

	DB    *gorm.DB     // 原生 SQL（CAS/RETURNING）与事务用
	Query *query.Query // gorm gen DAO
}

func NewServiceContext(c config.Config) *ServiceContext {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("wallet_svr connect cpay_db: %v", err)
	}

	return &ServiceContext{
		Config: c,
		DB:     db,
		Query:  query.Use(db),
	}
}
