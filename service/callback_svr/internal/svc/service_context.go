package svc

// 依赖 providers：注入关系见 wire.go（kessoku 编译期 DI）
import (
	"context"
	"log"
	"net/http"
	"time"

	"coin-pay/common/dao/query"
	"coin-pay/common/mq"
	"coin-pay/service/callback_svr/internal/config"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type ServiceContext struct {
	Config     config.Config
	DB         *gorm.DB
	Query      *query.Query
	Broker     *mq.Broker
	HTTPClient *http.Client // 投递商家回调端点专用（超时独立于默认客户端）
}

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		log.Fatalf("callback_svr connect cpay_db: %v", err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func NewHTTPClient(c config.Config) *http.Client {
	timeout := time.Duration(c.HTTPTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

func assembleServiceContext(c config.Config, db *gorm.DB, q *query.Query, b *mq.Broker, hc *http.Client) *ServiceContext {
	return &ServiceContext{Config: c, DB: db, Query: q, Broker: b, HTTPClient: hc}
}
