package logic

import (
	"coin-pay/common/mq"
	"coin-pay/service/order_svr/internal/deps"
	walletclient "coin-pay/service/wallet_svr/wallet_client"
)

// logicDeps logic 层业务依赖（main 启动经 di 注入）
var logicDeps *deps.Deps

func InitDeps(d *deps.Deps) { logicDeps = d }

func Deps() *deps.Deps { return logicDeps }

// 便捷访问（logic 内引用）
func Wallet() walletclient.Wallet { return logicDeps.Wallet }
func Broker() *mq.Broker          { return logicDeps.Broker }
