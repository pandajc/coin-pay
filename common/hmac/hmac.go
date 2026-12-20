// Package hmac 商家接口签名工具（td_v3.md §4.4）
// 入站：stringToSign = X-Timestamp + "\n" + METHOD + "\n" + PATH + "\n" + SHA256_HEX(body)
// 出站：stringToSign = X-Timestamp + "\n" + body
package hmac

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// Sign 计算 HMAC-SHA256，返回 hex 小写
func Sign(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// SignString 便捷包装：签名拼接串由调用方按规范组装后传入
func SignString(secret, stringToSign string) string {
	return Sign(secret, []byte(stringToSign))
}

// Verify 常量时间比较，sig 大小写不敏感
func Verify(secret string, payload []byte, sig string) bool {
	expect := Sign(secret, payload)
	got := strings.ToLower(strings.TrimSpace(sig))
	if len(got) != len(expect) {
		return false
	}
	return hmac.Equal([]byte(expect), []byte(got))
}

// VerifyString 便捷包装
func VerifyString(secret, stringToSign, sig string) bool {
	return Verify(secret, []byte(stringToSign), sig)
}

// BodyHash 计算 body 的 SHA256 hex（入站签名串第 4 段）
func BodyHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// BuildIncomingStringToSign 组装入站签名串（td_v3 §4.4）
func BuildIncomingStringToSign(timestamp, method, path string, body []byte) string {
	return fmt.Sprintf("%s\n%s\n%s\n%s", timestamp, strings.ToUpper(method), path, BodyHash(body))
}

// BuildOutgoingStringToSign 组装出站签名串（回调/Webhook）
func BuildOutgoingStringToSign(timestamp string, body []byte) string {
	return fmt.Sprintf("%s\n%s", timestamp, string(body))
}

// NonceKey 防重放 Redis key：cpay:nonce:{merchantID}:{nonce}（key 拼装，不碰 redis）
func NonceKey(merchantID int64, nonce string) string {
	return fmt.Sprintf("cpay:nonce:%d:%s", merchantID, nonce)
}
