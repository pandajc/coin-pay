//go:generate go tool kessoku $GOFILE

package di

import (
	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"

	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(NewRedis),
	kessoku.Provide(svc.NewServiceContext),
)

var _ = kessoku.Inject[*deps.Deps](
	"NewDeps",
	kessoku.Async(kessoku.Provide(NewOrderClient)),
	kessoku.Async(kessoku.Provide(NewWalletClient)),
	kessoku.Async(kessoku.Provide(NewAuthMiddlewares)),
	kessoku.Provide(NewSecretBox),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewRepos),
	kessoku.Provide(assembleDeps),
)
