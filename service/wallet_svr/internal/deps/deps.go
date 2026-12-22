// Package deps wallet_svr 业务依赖（di 构造后注入 cron/worker/logic）：
// RPC/Kafka 等连接资源由 deps 传递，svc.ServiceContext 只保留全局资源（Config/DB/Query/Repos）。
package deps

import (
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/internal/derive"
)

type Deps struct {
	Query   *query.Query
	Repos   *repo.Repos
	Signer  sign_client.Sign // sign_svr（父地址生成/子地址签名）
	Broker  *mq.Broker       // Kafka（wallet.address.created 发布）
	Deriver *derive.Deriver  // 地址池自动补给引擎
}
