// Package deps callback_svr 业务依赖（di 构造，deliver 结构体注入）。
package deps

import (
	"coin-pay/common/dao/query"
	"coin-pay/common/mq"
	"coin-pay/common/secret"

	"net/http"
)

type Deps struct {
	Broker     *mq.Broker
	HTTPClient *http.Client
	Query      *query.Query
	Box        *secret.Box // api_secret_enc AES-256-GCM 解密（回调签名用）
}

func New(broker *mq.Broker, hc *http.Client, q *query.Query, box *secret.Box) *Deps {
	return &Deps{Broker: broker, HTTPClient: hc, Query: q, Box: box}
}
