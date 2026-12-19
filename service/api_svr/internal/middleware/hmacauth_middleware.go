// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package middleware

import (
	"context"
	"net/http"

	"coin-pay/common/dao/query"

	"github.com/zeromicro/go-zero/core/logx"
)

type ctxMerchantIDKey struct{}

type HmacAuthMiddleware struct {
	q *query.Query
}

func NewHmacAuthMiddleware(q *query.Query) *HmacAuthMiddleware {
	return &HmacAuthMiddleware{q: q}
}

func (m *HmacAuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Merchant-Key")
		if key == "" || r.Header.Get("X-Timestamp") == "" || r.Header.Get("X-Signature") == "" {
			http.Error(w, "missing signature headers", http.StatusUnauthorized)
			return
		}

		mt, err := m.q.MerchantTab.WithContext(r.Context()).
			Where(m.q.MerchantTab.APIKey.Eq(key)).
			First()
		if err != nil {
			logx.Errorf("merchant not found by api_key: %v", err)
			http.Error(w, "invalid api key", http.StatusUnauthorized)
			return
		}
		if mt.Status != 1 {
			http.Error(w, "merchant disabled", http.StatusUnauthorized)
			return
		}

		// TODO(td_v3 §4.4)：完整验签——
		//  1. |now - X-Timestamp| <= 300s
		//  2. X-Nonce 防重放（Redis SET cpay:nonce:{merchant_id}:{nonce} NX EX 300）
		//  3. HMAC-SHA256(secret, timestamp + "\n" + method + "\n" + path + "\n" + sha256(body)) 常量时间比较
		//     （secret 来自 api_secret_enc 解密；轮换期再验 prev_api_secret_enc）

		ctx := context.WithValue(r.Context(), ctxMerchantIDKey{}, mt.ID)
		next(w, r.WithContext(ctx))
	}
}

// MerchantIDFromCtx 供 logic 层取商家 ID（HmacAuth 注入）
func MerchantIDFromCtx(ctx context.Context) (int64, bool) {
	v, ok := ctx.Value(ctxMerchantIDKey{}).(int64)
	return v, ok
}
