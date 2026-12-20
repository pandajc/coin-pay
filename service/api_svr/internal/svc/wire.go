//go:generate go tool kessoku $GOFILE

package svc

import (
	"github.com/mazrean/kessoku"
)

// NewServiceContext 由 kessoku 生成（wire_band.go）：
//
//	func NewServiceContext(ctx context.Context, c config.Config) (*ServiceContext, error)
//
// DB 与 RPC 客户端/中间件并行初始化（Async），Query 等 DB 就绪后串行。
var _ = kessoku.Inject[*ServiceContext](
	"NewServiceContext",
	kessoku.Async(kessoku.Provide(NewDB)),
	kessoku.Async(kessoku.Provide(NewOrderClient)),
	kessoku.Async(kessoku.Provide(NewAuthMiddlewares)),
	kessoku.Provide(NewQuery),
	kessoku.Provide(assembleServiceContext),
)
