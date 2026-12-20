//go:generate go tool kessoku $GOFILE

package svc

import (
	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(NewBroker),
	kessoku.Provide(NewSigner),
	kessoku.Provide(NewDeriver),
	kessoku.Provide(assembleServiceContext),
)
