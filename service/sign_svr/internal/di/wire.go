//go:generate go tool kessoku $GOFILE

package di

import (
	"coin-pay/service/sign_svr/internal/svc"

	"github.com/mazrean/kessoku"
)

var _ = kessoku.Inject[*svc.ServiceContext](
	"NewServiceContext",
	kessoku.Provide(NewKeystore),
	kessoku.Provide(assembleServiceContext),
)
