// Package hdwallet BIP39 助记词 + BIP44 路径派生（方案 B：派生全部收归 sign_svr）
//
// 路径约定（与主流 HD 钱包一致的 BIP44，多一层子地址延伸）：
//
//	父地址 = m/44'/60'/0'/0/{parent_index}          （标准 BIP44 external 地址）
//	子地址 = m/44'/60'/0'/0/{parent_index}/{child_index}
//
// 前 3 段硬化（'），parent/child 段非硬化；index 全程确定性派生，重复调用结果恒定。
// 私钥只从助记词按需派生（内存即用即毁），不单独落盘。
package hdwallet

import (
	"fmt"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/tyler-smith/go-bip32"
	"github.com/tyler-smith/go-bip39"
)

const (
	hardened  = bip32.FirstHardenedChild
	purpose   = hardened + 44 // BIP44
	coinType  = hardened + 60 // ETH
	account   = hardened      // 0'
	change    = 0             // external chain
	entropySz = 128           // 12 个助记词
)

// NewMnemonic 生成新助记词（12 词）
func NewMnemonic() (string, error) {
	entropy, err := bip39.NewEntropy(entropySz)
	if err != nil {
		return "", fmt.Errorf("hdwallet: entropy: %w", err)
	}
	mnemonic, err := bip39.NewMnemonic(entropy)
	if err != nil {
		return "", fmt.Errorf("hdwallet: mnemonic: %w", err)
	}
	return mnemonic, nil
}

// MasterKey 助记词 → BIP32 主密钥
func MasterKey(mnemonic string) (*bip32.Key, error) {
	master, err := bip32.NewMasterKey(bip39.NewSeed(mnemonic, ""))
	if err != nil {
		return nil, fmt.Errorf("hdwallet: master key: %w", err)
	}
	return master, nil
}

// DerivePath 沿 BIP32 路径逐级派生
func DerivePath(master *bip32.Key, path []uint32) (*bip32.Key, error) {
	key := master
	var err error
	for _, seg := range path {
		if key, err = key.NewChildKey(seg); err != nil {
			return nil, fmt.Errorf("hdwallet: derive segment %d: %w", seg, err)
		}
	}
	return key, nil
}

// ParentPath 父地址路径 m/44'/60'/0'/0/{parentIndex}
func ParentPath(parentIndex uint32) []uint32 {
	return []uint32{purpose, coinType, account, change, parentIndex}
}

// ChildPath 子地址路径 m/44'/60'/0'/0/{parentIndex}/{childIndex}
func ChildPath(parentIndex, childIndex uint32) []uint32 {
	return []uint32{purpose, coinType, account, change, parentIndex, childIndex}
}

// KeyAddress BIP32 私钥节点 → ETH EOA 地址（EIP-55 校验和）
func KeyAddress(key *bip32.Key) (string, error) {
	if !key.IsPrivate {
		return "", fmt.Errorf("hdwallet: address requires private key node")
	}
	priv, err := crypto.ToECDSA(key.Key)
	if err != nil {
		return "", fmt.Errorf("hdwallet: to ecdsa: %w", err)
	}
	return crypto.PubkeyToAddress(priv.PublicKey).Hex(), nil
}
