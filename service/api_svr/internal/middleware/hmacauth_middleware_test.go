package middleware

// HmacAuth 中间件集成测试（td_v3 §4.4）：真 redis（127.0.0.1:6379，走 dbx 同款本机实例）。
// 覆盖：正常通过 / 缺头 / 禁用商家 / 时间窗外 / 签名篡改（且不占 nonce）/ nonce 重放 /
// prev secret 轮换 / redis 故障降级放行。
import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coinhmac "coin-pay/common/hmac"
	"coin-pay/common/secret"

	"github.com/zeromicro/go-zero/core/stores/redis"
)

const (
	testAPIKey   = "mk_test_key_01"
	testEncKey   = "test-secret-enc-key"
	testSecretA  = "ms_secret_current"
	testSecretB  = "ms_secret_previous"
	testMerchant = int64(7)
)

// fakeMerchantQueryer 内存版 Queryer
type fakeMerchantQueryer struct {
	enc    string
	prev   string
	status int16
}

func (f *fakeMerchantQueryer) MerchantByKey(ctx context.Context, key string) (int64, string, string, int16, error) {
	return testMerchant, f.enc, f.prev, f.status, nil
}

func newTestBox(t *testing.T) *secret.Box {
	t.Helper()
	box, err := secret.New(testEncKey)
	if err != nil {
		t.Fatalf("secret.New: %v", err)
	}
	return box
}

func encSecret(t *testing.T, box *secret.Box, plain string) string {
	t.Helper()
	enc, err := box.Encrypt(plain)
	if err != nil {
		t.Fatalf("box.Encrypt: %v", err)
	}
	return enc
}

// signedRequest 按 td_v3 §4.4 入站签名规范构造请求
func signedRequest(t *testing.T, method, path, body, apiSecret, nonce string) *http.Request {
	t.Helper()
	ts := fmt.Sprintf("%d", time.Now().Unix())
	bodyHash := sha256.Sum256([]byte(body))
	sts := ts + "\n" + method + "\n" + path + "\n" + hex.EncodeToString(bodyHash[:])
	mac := hmac.New(sha256.New, []byte(apiSecret))
	mac.Write([]byte(sts))

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Merchant-Key", testAPIKey)
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Nonce", nonce)
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	return req
}

// serve 跑一遍中间件链，返回响应码与捕获到的 merchant id
func serve(t *testing.T, m *HmacAuthMiddleware, req *http.Request) (int, int64, bool) {
	t.Helper()
	var (
		code     int
		merchID  int64
		gotCtxID bool
	)
	h := m.Handle(func(w http.ResponseWriter, r *http.Request) {
		id, ok := MerchantIDFromCtx(r.Context())
		gotCtxID = ok
		merchID = id
		w.WriteHeader(http.StatusOK)
	})
	rr := httptest.NewRecorder()
	h(rr, req)
	code = rr.Code
	return code, merchID, gotCtxID
}

func newNonce() string {
	return fmt.Sprintf("n-%d", time.Now().UnixNano())
}

func newLiveRedis(t *testing.T) *redis.Redis {
	t.Helper()
	return redis.MustNewRedis(redis.RedisConf{Host: "127.0.0.1:6379", Type: redis.NodeType})
}

// 1. 正常通过：POST + GET（GET 无 body，哈希空串）均 200 且 ctx 注入 merchant id
func TestValidRequestPasses(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	body := `{"amount":"1.5"}`
	code, id, ok := serve(t, m, signedRequest(t, "POST", "/api/v1/payments", body, testSecretA, newNonce()))
	if code != http.StatusOK || !ok || id != testMerchant {
		t.Fatalf("POST: code=%d id=%d ok=%v, want 200/%d/true", code, id, ok, testMerchant)
	}

	code, _, _ = serve(t, m, signedRequest(t, "GET", "/api/v1/payments/P1", "", testSecretA, newNonce()))
	if code != http.StatusOK {
		t.Fatalf("GET: code=%d, want 200", code)
	}
}

// 2. 缺任一签名头 → 401
func TestMissingHeaderRejected(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	req := signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretA, newNonce())
	req.Header.Del("X-Nonce")
	if code, _, _ := serve(t, m, req); code != http.StatusUnauthorized {
		t.Fatalf("code=%d, want 401", code)
	}
}

// 3. 商家禁用（status != 1）→ 401
func TestDisabledMerchantRejected(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 2},
		newLiveRedis(t), box, 300)

	code, _, _ := serve(t, m, signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretA, newNonce()))
	if code != http.StatusUnauthorized {
		t.Fatalf("code=%d, want 401", code)
	}
}

// 4. 时间窗外（±301s）→ 401
func TestTimestampOutsideWindowRejected(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	req := signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretA, newNonce())
	req.Header.Set("X-Timestamp", fmt.Sprintf("%d", time.Now().Add(-301*time.Second).Unix()))
	// 重签：时间戳变了签名串也要跟着变，保证 401 是窗口判定而非签名失败
	ts := req.Header.Get("X-Timestamp")
	sum := sha256.Sum256([]byte(`{}`))
	sts := ts + "\nPOST\n/api/v1/payments\n" + hex.EncodeToString(sum[:])
	mac := hmac.New(sha256.New, []byte(testSecretA))
	mac.Write([]byte(sts))
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))

	if code, _, _ := serve(t, m, req); code != http.StatusUnauthorized {
		t.Fatalf("code=%d, want 401", code)
	}
}

//  5. 签名篡改 → 401，且该 nonce 未被占：改回正确签名后同 nonce 仍可通过
//     （验证"先验签后占位"时序，堵住垃圾签名抢注 nonce 打掉合法请求的 DoS）
func TestTamperedSignatureDoesNotBurnNonce(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	nonce := newNonce()
	bad := signedRequest(t, "POST", "/api/v1/payments", `{"amount":"1.5"}`, testSecretA, nonce)
	bad.Header.Set("X-Signature", strings.Repeat("0", 64))
	if code, _, _ := serve(t, m, bad); code != http.StatusUnauthorized {
		t.Fatalf("tampered: code=%d, want 401", code)
	}

	good := signedRequest(t, "POST", "/api/v1/payments", `{"amount":"1.5"}`, testSecretA, nonce)
	if code, _, _ := serve(t, m, good); code != http.StatusOK {
		t.Fatalf("retry same nonce after tamper: code=%d, want 200（nonce 不应被坏签名占用）", code)
	}
}

// 6. nonce 重放：合法请求后原样重放 → 401
func TestNonceReplayRejected(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	req := signedRequest(t, "POST", "/api/v1/payments", `{"amount":"1.5"}`, testSecretA, newNonce())
	if code, _, _ := serve(t, m, req); code != http.StatusOK {
		t.Fatalf("first: code=%d, want 200", code)
	}
	// 同 nonce 重放（时间戳/签名全部一致）
	if code, _, _ := serve(t, m, req); code != http.StatusUnauthorized {
		t.Fatalf("replay: code=%d, want 401", code)
	}
}

// 7. 密钥轮换：当前 secret 验不过 → prev secret 兼容通过
func TestRotationPrevSecretAccepted(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{
		enc:    encSecret(t, box, testSecretA),
		prev:   encSecret(t, box, testSecretB),
		status: 1,
	}, newLiveRedis(t), box, 300)

	code, id, ok := serve(t, m, signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretB, newNonce()))
	if code != http.StatusOK || !ok || id != testMerchant {
		t.Fatalf("prev-secret: code=%d id=%d ok=%v, want 200", code, id, ok)
	}
	// 无 prev 时用旧 secret 必须拒
	mNoPrev := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)
	code, _, _ = serve(t, mNoPrev, signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretB, newNonce()))
	if code != http.StatusUnauthorized {
		t.Fatalf("prev-missing: code=%d, want 401", code)
	}
}

// 8. redis 故障降级：连接不通时有效签名仍放行（仅验签），无效签名仍拒
func TestDeadRedisDegrades(t *testing.T) {
	box := newTestBox(t)
	dead := redis.New("127.0.0.1:1") // 无 ping，调用时才报错
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1}, dead, box, 300)

	code, _, _ := serve(t, m, signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretA, newNonce()))
	if code != http.StatusOK {
		t.Fatalf("dead-redis valid sig: code=%d, want 200（降级放行）", code)
	}
	code, _, _ = serve(t, m, signedRequest(t, "POST", "/api/v1/payments", `{}`, "wrong", newNonce()))
	if code != http.StatusUnauthorized {
		t.Fatalf("dead-redis bad sig: code=%d, want 401", code)
	}
}

// 9. nil redis（未配置）：同降级语义
func TestNilRedisDegrades(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1}, nil, box, 300)

	code, _, _ := serve(t, m, signedRequest(t, "POST", "/api/v1/payments", `{}`, testSecretA, newNonce()))
	if code != http.StatusOK {
		t.Fatalf("nil-redis: code=%d, want 200", code)
	}
}

// 10. coinhmac 与中间件签名串一致性：common/hmac 组装的签名中间件必须能验
func TestStringToSignContract(t *testing.T) {
	box := newTestBox(t)
	m := NewHmacAuth(&fakeMerchantQueryer{enc: encSecret(t, box, testSecretA), status: 1},
		newLiveRedis(t), box, 300)

	body := []byte(`{"pay_id":"P1"}`)
	fixed := fmt.Sprintf("%d", time.Now().Unix())
	sts := coinhmac.BuildIncomingStringToSign(fixed, "POST", "/api/v1/payments", body)

	req := signedRequest(t, "POST", "/api/v1/payments", string(body), testSecretA, newNonce())
	req.Header.Set("X-Timestamp", fixed)
	req.Header.Set("X-Signature", coinhmac.SignString(testSecretA, sts))

	if code, _, _ := serve(t, m, req); code != http.StatusOK {
		t.Fatalf("contract: code=%d, want 200（common/hmac 与中间件签名串不一致）", code)
	}
}
