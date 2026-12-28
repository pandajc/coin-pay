// Package eip712 用户侧退款申请的 EIP-712 消息构造与验签（common/hmac 之外的第二套用户签名体系）。
//
// 适用场景：订单 CLOSED 后扫链才发现的晚付入账（tx_receipt_tab.mismatch_reason=ORDER_CLOSED），
// 不回调商家、资金滞留在已关闭订单的充值地址上；原支付钱包用户凭本签名发起退款申请
// （api_svr internal/refund 包负责资格校验与幂等落库）。
//
// 签名结构（前后端必须逐字段一致；前端 viem signTypedData / 后端 go-ethereum apitypes，
// 互操作性由 verify_test.go 的 viem 生成向量锁定）：
//
//	domain:   { name: "CoinPay", version: "1", chainId: <支付单链 ID> }
//	message:  CoinPayRefund(uint256 merchantId, string merchantOrderId, string payId,
//	                       address payer, uint256 nonce, uint256 timestamp, bool coinPayRefund)
//
// 各字段绑定目的：
//   - merchantId/merchantOrderId/payId：把签名钉死到这笔支付单（防跨单重放）；
//   - payer：显式写明退款收款人=原支付钱包（服务端另强制 recovered==原支付 from_addr）；
//   - nonce：防重放，服务端 (merchant_id, nonce) 唯一键兜底；
//   - timestamp：新鲜度窗口，服务端拒绝过期签名；
//   - coinPayRefund=true：域标签（用户在钱包里能明确看到"这是 CoinPay 退款授权"）。
package eip712

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

const (
	// DomainName / DomainVersion EIP-712 domain（与收银台前端 refund.ts 保持一致）
	DomainName    = "CoinPay"
	DomainVersion = "1"
	// PrimaryType 主消息类型名
	PrimaryType = "CoinPayRefund"
	// SigMaxAgeSec 签名 timestamp 新鲜度窗口（秒）：与 HMAC 验签窗口同级
	SigMaxAgeSec int64 = 300
)

// RefundMessage CoinPayRefund 消息体（金额不在签名内：退款额=晚付实付，由服务端按回执定死）
type RefundMessage struct {
	MerchantID      int64
	MerchantOrderNo string
	PayID           string
	Payer           common.Address
	Nonce           *big.Int // uint256 十进制
	Timestamp       int64    // unix 秒
	CoinPayRefund   bool
}

var refundTypes = apitypes.Types{
	"EIP712Domain": {
		{Name: "name", Type: "string"},
		{Name: "version", Type: "string"},
		{Name: "chainId", Type: "uint256"},
	},
	PrimaryType: {
		{Name: "merchantId", Type: "uint256"},
		{Name: "merchantOrderId", Type: "string"},
		{Name: "payId", Type: "string"},
		{Name: "payer", Type: "address"},
		{Name: "nonce", Type: "uint256"},
		{Name: "timestamp", Type: "uint256"},
		{Name: "coinPayRefund", Type: "bool"},
	},
}

// BuildRefundTypedData 构造签名用 TypedData（前端 signTypedData 的同一棵消息树）
func BuildRefundTypedData(chainID int64, m *RefundMessage) apitypes.TypedData {
	return apitypes.TypedData{
		Types: refundTypes,
		PrimaryType: PrimaryType,
		Domain: apitypes.TypedDataDomain{
			Name:    DomainName,
			Version: DomainVersion,
			ChainId: math.NewHexOrDecimal256(chainID),
		},
		Message: apitypes.TypedDataMessage{
			"merchantId":      new(big.Int).SetInt64(m.MerchantID).String(),
			"merchantOrderId": m.MerchantOrderNo,
			"payId":           m.PayID,
			"payer":           m.Payer.Hex(),
			"nonce":           m.Nonce.String(),
			"timestamp":       new(big.Int).SetInt64(m.Timestamp).String(),
			"coinPayRefund":   m.CoinPayRefund,
		},
	}
}

// RefundSighash EIP-712 摘要（\x19\x01 domainSeparator + structHash）
func RefundSighash(chainID int64, m *RefundMessage) ([]byte, error) {
	if m.Nonce == nil || m.Nonce.Sign() < 0 {
		return nil, errors.New("invalid nonce")
	}
	td := BuildRefundTypedData(chainID, m)
	sighash, _, err := apitypes.TypedDataAndHash(td)
	if err != nil {
		return nil, fmt.Errorf("eip712 hash: %w", err)
	}
	return sighash, nil
}

// RecoverRefundSigner 从 65 字节 EIP-712 签名（0x 前缀 hex，v=27/28 或 0/1 均可）恢复签名者地址
func RecoverRefundSigner(chainID int64, m *RefundMessage, sigHex string) (common.Address, error) {
	raw, err := hex.DecodeString(strings.TrimPrefix(sigHex, "0x"))
	if err != nil {
		return common.Address{}, errors.New("signature not hex")
	}
	if len(raw) != 65 {
		return common.Address{}, fmt.Errorf("signature length %d, want 65 (r||s||v)", len(raw))
	}
	if raw[64] >= 27 {
		raw[64] -= 27 // 钱包 eth_signTypedData_v4 返回 v∈{27,28}，归一到 {0,1}
	}
	if raw[64] > 1 {
		return common.Address{}, errors.New("invalid recovery id")
	}
	sighash, err := RefundSighash(chainID, m)
	if err != nil {
		return common.Address{}, err
	}
	pub, err := crypto.Ecrecover(sighash, raw)
	if err != nil {
		return common.Address{}, fmt.Errorf("ecrecover: %w", err)
	}
	pubKey, err := crypto.UnmarshalPubkey(pub)
	if err != nil {
		return common.Address{}, fmt.Errorf("unmarshal pub: %w", err)
	}
	return crypto.PubkeyToAddress(*pubKey), nil
}
