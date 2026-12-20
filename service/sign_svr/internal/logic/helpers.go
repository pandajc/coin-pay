package logic

import (
	"crypto/ecdsa"
	"fmt"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/tyler-smith/go-bip32"
)

// ecdsaFromBip32 BIP32 私钥节点 → geth ecdsa（签名用；32B 序列化路径已由库保证）
func ecdsaFromBip32(key *bip32.Key) (*ecdsa.PrivateKey, error) {
	if !key.IsPrivate {
		return nil, fmt.Errorf("require private key node")
	}
	return crypto.ToECDSA(key.Key)
}
