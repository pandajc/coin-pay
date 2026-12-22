// 支付代币元数据列表（收银台 token 下拉/展示；公开接口，无需签名）
package token

import (
	"encoding/json"
	"net/http"
	"strconv"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"
	walletclient "coin-pay/service/wallet_svr/wallet_client"
)

// walletListTokensReq chainId 查询参数 → RPC req
func walletListTokensReq(chainId string) *walletclient.ListTokensReq {
	req := &walletclient.ListTokensReq{}
	if cid, err := strconv.ParseInt(chainId, 10, 64); err == nil {
		req.ChainId = cid
	}
	return req
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func ListTokensHandler(svcCtx *svc.ServiceContext, deps *deps.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tokens, err := deps.Wallet.ListTokens(r.Context(), walletListTokensReq(r.URL.Query().Get("chainId")))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, tokens)
	}
}
