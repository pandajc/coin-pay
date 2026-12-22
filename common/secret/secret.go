// Package secret AES-256-GCM 加解密（api_secret 入库/验签读取共用）。
// key = SHA256(SecretEncKey)；密文 = version(1B) || nonce(12B) || ciphertext。生产 key 走 KMS。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

const (
	valVer  = 0x01
	nonceSz = 12
)

var ErrBadEnvelope = errors.New("secret: bad ciphertext envelope")

type Box struct {
	aead cipher.AEAD
}

func New(secretKey string) (*Box, error) {
	sum := sha256.Sum256([]byte(secretKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Encrypt 明文 → hex 密文（入库）
func (b *Box) Encrypt(plain string) (string, error) {
	nonce := make([]byte, nonceSz)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := make([]byte, 0, 1+nonceSz+len(plain)+b.aead.Overhead())
	out = append(out, valVer)
	out = append(out, nonce...)
	out = b.aead.Seal(out, nonce, []byte(plain), nil)
	return hex.EncodeToString(out), nil
}

// Decrypt hex 密文 → 明文
func (b *Box) Decrypt(sealedHex string) (string, error) {
	sealed, err := hex.DecodeString(sealedHex)
	// 兼容：历史明文数据（未加密行，含奇数长度等非法 hex）原样返回；
	// 非法密文当明文只会验签失败，不会放大权限
	if err != nil {
		return sealedHex, nil
	}
	if len(sealed) < 1+nonceSz+b.aead.Overhead() || sealed[0] != valVer {
		// 兼容：历史明文数据（未加密行）原样返回
		return sealedHex, nil
	}
	plain, err := b.aead.Open(nil, sealed[1:1+nonceSz], sealed[1+nonceSz:], nil)
	if err != nil {
		return "", fmt.Errorf("secret: open: %w", err)
	}
	return string(plain), nil
}
