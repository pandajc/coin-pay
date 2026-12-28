package di

// providers：callback_svr 全局资源构造（原 svc providers 迁入）
import (
	"context"
	"net/http"
	"time"

	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/common/secret"
	"coin-pay/service/callback_svr/internal/config"
	"coin-pay/service/callback_svr/internal/deps"
	"coin-pay/service/callback_svr/internal/svc"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/zeromicro/go-zero/core/logx"
)

func NewDB(ctx context.Context, c config.Config) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(c.PostgresDSN), &gorm.Config{})
	if err != nil {
		panic(err)
	}
	return db, nil
}

func NewQuery(db *gorm.DB) *query.Query { return query.Use(db) }

func NewRepos(db *gorm.DB, q *query.Query) *repo.Repos { return repo.New(db, q) }

func NewBroker(c config.Config) *mq.Broker {
	return mq.NewBroker(mq.Config{Brokers: c.MQ.Brokers})
}

func NewHTTPClient(c config.Config) *http.Client {
	timeout := time.Duration(c.HTTPTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			// 并发上限 32 后，默认 MaxIdleConnsPerHost=2 会导致同商家高频断连重建
			//（每次 TLS 握手），要 ≥ 单商家可借到的最大并发
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

func NewSecretBox(c config.Config) *secret.Box {
	box, err := secret.New(c.SecretEncKey)
	if err != nil {
		logx.Must(err)
	}
	return box
}

func assembleServiceContext(c config.Config, db *gorm.DB) *svc.ServiceContext {
	return &svc.ServiceContext{Config: c, DB: db}
}

func assembleDeps(b *mq.Broker, hc *http.Client, q *query.Query, repos *repo.Repos, box *secret.Box) *deps.Deps {
	return deps.New(b, hc, q, box)
}
