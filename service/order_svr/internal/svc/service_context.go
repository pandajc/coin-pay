package svc

import (
	"log"

	"coin-pay/common/dao/query"
	"coin-pay/service/order_svr/internal/config"
	walletclient "coin-pay/service/wallet_svr/wallet_client"

	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config

	DB     *gorm.DB         // 复式写入/原生 SQL 用
	Query  *query.Query     // gorm gen DAO
	Wallet walletclient.Wallet // wallet-svr（zrpc 直连）
}

func NewServiceContext(c config.Config) *ServiceContext {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("order_svr connect cpay_db: %v", err)
	}

	return &ServiceContext{
		Config: c,
		DB:     db,
		Query:  query.Use(db),
		Wallet: walletclient.NewWallet(zrpc.MustNewClient(c.WalletRpc)),
	}
}
