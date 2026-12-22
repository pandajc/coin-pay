// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package payment

import (
	"net/http"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/logic/payment"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 商家查询支付单
func GetPaymentHandler(svcCtx *svc.ServiceContext, deps *deps.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.GetPaymentReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := payment.NewGetPaymentLogic(r.Context(), svcCtx, deps)
		resp, err := l.GetPayment(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
