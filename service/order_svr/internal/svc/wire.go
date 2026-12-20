//go:generate go tool kessoku $GOFILE

package svc

import (
	"github.com/mazrean/kessoku"
)

// NewServiceContext 由 kessoku 生成（wire_band.go）：
//
//	func NewServiceContext(ctx context.Context, c config.Config) (*ServiceContext, error)
var _ = kessoku.Inject[*ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Async(kessoku.Provide(NewWallet)),
	kessoku.Async(kessoku.Provide(NewBroker)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(assembleServiceContext),
)
