package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"context"
	"log"

	"coin-pay/common/dao/query"
	"coin-pay/common/mq"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/internal/config"
	"coin-pay/service/wallet_svr/internal/derive"

	"github.com/zeromicro/go-zero/zrpc"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config  config.Config
	DB      *gorm.DB         // 原生 SQL（CAS/RETURNING）与事务用
	Query   *query.Query     // gorm gen DAO
	Broker  *mq.Broker       // Kafka（wallet.address.created）
	Signer  sign_client.Sign // sign_svr 客户端（父地址生成/子地址签名）
	Deriver *derive.Deriver  // 地址池自动补给（父子派生）
}

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("wallet_svr connect cpay_db: %v", err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func NewSigner(c config.Config) sign_client.Sign {
	return sign_client.NewSign(zrpc.MustNewClient(c.SignRpc, zrpc.WithNonBlock()))
}

func NewDeriver(c config.Config, q *query.Query, s sign_client.Sign, b *mq.Broker) *derive.Deriver {
	return derive.New(c, q, s, b)
}

func assembleServiceContext(c config.Config, db *gorm.DB, q *query.Query, b *mq.Broker, s sign_client.Sign, d *derive.Deriver) *ServiceContext {
	return &ServiceContext{Config: c, DB: db, Query: q, Broker: b, Signer: s, Deriver: d}
}
