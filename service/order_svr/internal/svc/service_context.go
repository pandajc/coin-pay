package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"context"
	"log"

	"coin-pay/common/dao/query"
	"coin-pay/common/mq"
	"coin-pay/service/order_svr/internal/config"
	walletclient "coin-pay/service/wallet_svr/wallet_client"

	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config config.Config

	DB     *gorm.DB            // 复式写入/原生 SQL 用
	Query  *query.Query        // gorm gen DAO
	Wallet walletclient.Wallet // wallet-svr（zrpc 直连）
	Broker *mq.Broker          // Kafka（mock 确认后发 payment.confirmed）
}

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("order_svr connect cpay_db: %v", err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

func NewWallet(c config.Config) walletclient.Wallet {
	return walletclient.NewWallet(zrpc.MustNewClient(c.WalletRpc))
}

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func assembleServiceContext(c config.Config, db *gorm.DB, q *query.Query, w walletclient.Wallet, b *mq.Broker) *ServiceContext {
	return &ServiceContext{Config: c, DB: db, Query: q, Wallet: w, Broker: b}
}
