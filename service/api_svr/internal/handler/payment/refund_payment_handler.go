package payment

import (
	"net/http"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/logic/payment"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 商家提交退款申请（晚付异常订单；用户 EIP-712 签名，签名者须为原支付钱包）
func RefundPaymentHandler(svcCtx *svc.ServiceContext, deps *deps.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.MerchantRefundReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := payment.NewRefundPaymentLogic(r.Context(), svcCtx, deps)
		resp, err := l.RefundPayment(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
