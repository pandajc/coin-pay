// HMAC 入站验签中间件（td_v3 §4.4 完整版）
//  1. api_key → merchant（status=1）
//  2. |now - X-Timestamp| ≤ 300s（窗口可配）
//  3. 重算 HMAC-SHA256(secret, timestamp\n method\n path\n sha256hex(body))，常量时间比较
//     （secret 由 api_secret_enc AES-GCM 解密；轮换期兼容 prev_api_secret_enc）
//  4. 验签通过后才 SET cpay:nonce:{merchant_id}:{nonce} NX EX 300 防重放
//     （先验签后占位：攻击者无法用垃圾签名抢注 nonce 打掉合法请求）
package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	coinhmac "coin-pay/common/hmac"
	"coin-pay/common/secret"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type ctxMerchantIDKey struct{}

const nonceTTL = 300 // 秒

type HmacAuthMiddleware struct {
	q      Queryer
	rds    *redis.Redis
	box    *secret.Box
	window int64 // 秒
}

// Queryer 便于单测注入的最小接口（ctx 贯穿：DB 查询随请求取消/超时）
type Queryer interface {
	MerchantByKey(ctx context.Context, key string) (id int64, secretEnc, prevSecretEnc string, status int16, err error)
}

func NewHmacAuth(q Queryer, rds *redis.Redis, box *secret.Box, windowSeconds int64) *HmacAuthMiddleware {
	if windowSeconds <= 0 {
		windowSeconds = 300
	}
	return &HmacAuthMiddleware{q: q, rds: rds, box: box, window: windowSeconds}
}

func (m *HmacAuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Merchant-Key")
		ts := r.Header.Get("X-Timestamp")
		nonce := r.Header.Get("X-Nonce")
		sig := r.Header.Get("X-Signature")
		if key == "" || ts == "" || nonce == "" || sig == "" {
			http.Error(w, "missing signature headers", http.StatusUnauthorized)
			return
		}

		id, secretEnc, prevEnc, status, err := m.q.MerchantByKey(r.Context(), key)
		if err != nil || status != 1 {
			http.Error(w, "invalid api key", http.StatusUnauthorized)
			return
		}

		// 1. 时间窗
		tsSec, perr := strconv.ParseInt(ts, 10, 64)
		if perr != nil ||
			math.Abs(float64(time.Now().Unix()-tsSec)) > float64(m.window) {
			http.Error(w, "timestamp out of window", http.StatusUnauthorized)
			return
		}

		// 2. body 摘要
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(io.LimitReader(r.Body, 1<<20))
			r.Body = io.NopCloser(bytes.NewReader(body))
		}
		sum := sha256.Sum256(body)

		// 3. 常量时间比较（当前 secret → prev secret 轮换兼容）；先验签，验过再占 nonce
		stringToSign := ts + "\n" + r.Method + "\n" + r.URL.Path + "\n" + hex.EncodeToString(sum[:])
		secretNow, derr := m.box.Decrypt(secretEnc)
		if derr == nil && hmacVerify(secretNow, stringToSign, sig) {
			m.claimNonce(w, r, next, id, nonce)
			return
		}
		if prevEnc != "" {
			if secretPrev, perr2 := m.box.Decrypt(prevEnc); perr2 == nil && hmacVerify(secretPrev, stringToSign, sig) {
				m.claimNonce(w, r, next, id, nonce)
				return
			}
		}
		http.Error(w, "invalid signature", http.StatusUnauthorized)
	}
}

// claimNonce 验签通过后的防重放占位：SET NX EX 300 失败即重放；redis 故障降级放行（仅验签）
func (m *HmacAuthMiddleware) claimNonce(w http.ResponseWriter, r *http.Request, next http.HandlerFunc, id int64, nonce string) {
	if m.rds != nil {
		ok, rerr := m.rds.SetnxEx(nonceKey(id, nonce), "1", int(nonceTTL))
		if rerr != nil {
			logx.Errorf("nonce redis: %v（降级放行，仅验签）", rerr)
		} else if !ok {
			http.Error(w, "nonce replayed", http.StatusUnauthorized)
			return
		}
	}
	next(w, r.WithContext(context.WithValue(r.Context(), ctxMerchantIDKey{}, id)))
}

func hmacVerify(secret, stringToSign, sig string) bool {
	return coinhmac.VerifyString(secret, stringToSign, sig)
}

func nonceKey(merchantID int64, nonce string) string {
	return fmt.Sprintf("cpay:nonce:%d:%s", merchantID, nonce)
}

// MerchantIDFromCtx 供 logic 层取商家 ID（HmacAuth 注入）
func MerchantIDFromCtx(ctx context.Context) (int64, bool) {
	v, ok := ctx.Value(ctxMerchantIDKey{}).(int64)
	return v, ok
}
