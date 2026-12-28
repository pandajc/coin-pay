package eip712

// 互操作与防篡改回归：
//  1. viem signTypedData（收银台前端同一套 domain/types/message）生成的签名 →
//     go-ethereum apitypes 验签恢复出签名者（向量由 app/frontend_svr/node_modules/viem
//     离线生成，见 refund.go 包注释；改签名字段顺序/域值必须重生成）
//  2. 篡改消息任一绑定字段 / 换签名者密钥 → 恢复地址与 payer 不一致（业务层据此拒绝）
import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// viem 生成（anvil key0）：domain {CoinPay,1,31337}，消息见 case
const (
	viemSig   = "0x0187814040dbf0e18f7166ee9b44d75a5c58ec49717645b4e0b0fd332b4802980ad1da05fc1c193583034bdb018c9ca403afc4e745d34db640b65068809d95591c"
	anvilAddr = "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266"
)

func interopMsg() *RefundMessage {
	nonce, _ := new(big.Int).SetString("8721348726758173659827365982374659827364598", 10)
	return &RefundMessage{
		MerchantID:      1,
		MerchantOrderNo: "ORD-INTEROP-001",
		PayID:           "PINTEROP0001",
		Payer:           common.HexToAddress(anvilAddr),
		Nonce:           nonce,
		Timestamp:       1767000000,
		CoinPayRefund:   true,
	}
}

func TestRecoverRefundSigner_ViemInterop(t *testing.T) {
	addr, err := RecoverRefundSigner(31337, interopMsg(), viemSig)
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if want := common.HexToAddress(anvilAddr); addr != want {
		t.Fatalf("recovered %s, want %s", addr.Hex(), want.Hex())
	}
}

func TestRecoverRefundSigner_TamperCases(t *testing.T) {
	cases := map[string]func(m *RefundMessage) *RefundMessage{
		"换 payId":        func(m *RefundMessage) *RefundMessage { m.PayID = "POTHER"; return m },
		"换 merchantId":   func(m *RefundMessage) *RefundMessage { m.MerchantID = 2; return m },
		"换订单号":           func(m *RefundMessage) *RefundMessage { m.MerchantOrderNo = "ORD-X"; return m },
		"换 nonce":        func(m *RefundMessage) *RefundMessage { m.Nonce = big.NewInt(1); return m },
		"换 timestamp":    func(m *RefundMessage) *RefundMessage { m.Timestamp = 123; return m },
		"coinPayRefund=false": func(m *RefundMessage) *RefundMessage { m.CoinPayRefund = false; return m },
		"换链 ID":          nil, // 单独走 chainID 参数
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			m, chainID := interopMsg(), int64(31337)
			if mutate == nil {
				chainID = 1
			} else {
				m = mutate(m)
			}
			addr, err := RecoverRefundSigner(chainID, m, viemSig)
			if err != nil {
				t.Fatalf("recover: %v", err)
			}
			if addr == m.Payer {
				t.Fatalf("篡改后签名仍恢复出 payer，签名未绑定该字段: %s", name)
			}
		})
	}
}

// Go 侧自签自验（internal/refund 流程测试用同一构造）：密钥签名 → 恢复一致
func TestRecoverRefundSigner_GoSignRoundTrip(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	m := interopMsg()
	m.Payer = crypto.PubkeyToAddress(key.PublicKey)
	sig, err := crypto.Sign(mustSighash(t, 31337, m), key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	raw := make([]byte, 65)
	copy(raw, sig)
	raw[64] += 27 // 模拟钱包 v∈{27,28}
	addr, err := RecoverRefundSigner(31337, m, "0x"+common.Bytes2Hex(raw))
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if addr != m.Payer {
		t.Fatalf("round trip: got %s want %s", addr.Hex(), m.Payer.Hex())
	}
}

// 越界/坏格式输入
func TestRecoverRefundSigner_BadInput(t *testing.T) {
	m := interopMsg()
	if _, err := RecoverRefundSigner(31337, m, "0xzz"); err == nil {
		t.Fatal("非 hex 签名应报错")
	}
	if _, err := RecoverRefundSigner(31337, m, "0x00"); err == nil {
		t.Fatal("长度不足应报错")
	}
	// v 越界（>1 归一后仍 >1）
	mal := make([]byte, 65)
	mal[64] = 5
	if _, err := RecoverRefundSigner(31337, m, "0x"+common.Bytes2Hex(mal)); err == nil {
		t.Fatal("recovery id 越界应报错")
	}
}

func mustSighash(t *testing.T, chainID int64, m *RefundMessage) []byte {
	t.Helper()
	h, err := RefundSighash(chainID, m)
	if err != nil {
		t.Fatalf("sighash: %v", err)
	}
	return h
}
