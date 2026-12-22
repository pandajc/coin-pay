//go:generate go tool kessoku $GOFILE

package di

import (
	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/svc"

	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(svc.NewServiceContext),
)

var _ = kessoku.Inject[*deps.Deps](
	"NewDeps",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewRepos),
	kessoku.Async(kessoku.Provide(NewSigner)),
	kessoku.Provide(NewBroker),
	kessoku.Provide(NewDeriver),
	kessoku.Provide(NewDeps),
)
