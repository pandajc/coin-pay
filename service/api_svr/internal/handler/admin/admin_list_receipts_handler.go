// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package admin

import (
	"net/http"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/logic/admin"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	"github.com/zeromicro/go-zero/rest/httpx"
)

// 异常资金流水查询（review=1 待处理 / 0 仅记录）
func AdminListReceiptsHandler(svcCtx *svc.ServiceContext, deps *deps.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req types.AdminListReceiptsReq
		if err := httpx.Parse(r, &req); err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
			return
		}

		l := admin.NewAdminListReceiptsLogic(r.Context(), svcCtx, deps)
		resp, err := l.AdminListReceipts(&req)
		if err != nil {
			httpx.ErrorCtx(r.Context(), w, err)
		} else {
			httpx.OkJsonCtx(r.Context(), w, resp)
		}
	}
}
