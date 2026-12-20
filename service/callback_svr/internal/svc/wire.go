//go:generate go tool kessoku $GOFILE

package svc

import (
	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Async(kessoku.Provide(NewBroker)),
	kessoku.Async(kessoku.Provide(NewHTTPClient)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(assembleServiceContext),
)
