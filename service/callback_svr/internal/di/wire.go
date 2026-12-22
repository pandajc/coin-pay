//go:generate go tool kessoku $GOFILE

package di

import (
	"coin-pay/service/callback_svr/internal/deps"
	"coin-pay/service/callback_svr/internal/svc"

	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(svc.NewServiceContext),
)

var _ = kessoku.Inject[*deps.Deps](
	"NewDeps",
	kessoku.Async(kessoku.Provide(NewBroker)),
	kessoku.Async(kessoku.Provide(NewHTTPClient)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewRepos),
	kessoku.Provide(NewSecretBox),
	kessoku.Provide(assembleDeps),
)
