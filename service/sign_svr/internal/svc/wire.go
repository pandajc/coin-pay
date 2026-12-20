//go:generate go tool kessoku $GOFILE

package svc

import (
	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*ServiceContext](
	"NewServiceContext",
	kessoku.Provide(NewKeystore),
	kessoku.Provide(assembleServiceContext),
)
