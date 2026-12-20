package logic

// 签名闭环冒烟（不起 gRPC，直接打 logic 层）：
// GenerateParents → DeriveChildren → SignRawTx(child:{parent}/{idx})
// → 恢复签名者必须等于 DeriveChildren 返回的子地址
import (
	"context"
	"math/big"
	"testing"

	"coin-pay/service/sign_svr/internal/config"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func newTestCtx(t *testing.T) *svc.ServiceContext {
	t.Helper()
	keys, err := keystore.Open(t.TempDir(), "test-key")
	if err != nil {
		t.Fatalf("keystore open: %v", err)
	}
	return &svc.ServiceContext{Config: config.Config{}, Keys: keys}
}

func TestParentGenerateDeriveAndSignFlow(t *testing.T) {
	svcCtx := newTestCtx(t)
	ctx := context.Background()

	// 1. 批量生成父地址（首次自动引导助记词）
	gen := NewGenerateParentsLogic(ctx, svcCtx)
	resp, err := gen.GenerateParents(&sign.GenerateParentsReq{ChainId: 31337, Count: 2})
	if err != nil {
		t.Fatalf("GenerateParents: %v", err)
	}
	if len(resp.Parents) != 2 {
		t.Fatalf("want 2 parents, got %d", len(resp.Parents))
	}
	p0, p1 := resp.Parents[0], resp.Parents[1]
	if !common.IsHexAddress(p0.ParentAddr) {
		t.Fatalf("parent addr not EOA format: %s", p0.ParentAddr)
	}
	if p0.Seq != 0 || p1.Seq != 1 {
		t.Fatalf("parent seq should be 0,1 got %d,%d", p0.Seq, p1.Seq)
	}
	if p0.ParentAddr == p1.ParentAddr {
		t.Fatal("parents must be unique")
	}

	// 2. 批量派生子地址
	derive := NewDeriveChildrenLogic(ctx, svcCtx)
	dresp, err := derive.DeriveChildren(&sign.DeriveChildrenReq{ParentAddr: p0.ParentAddr, Count: 5})
	if err != nil {
		t.Fatalf("DeriveChildren: %v", err)
	}
	if len(dresp.Children) != 5 {
		t.Fatalf("want 5 children, got %d", len(dresp.Children))
	}
	seen := map[string]bool{}
	for i, c := range dresp.Children {
		if !common.IsHexAddress(c.Addr) {
			t.Fatalf("child %d not EOA format: %s", i, c.Addr)
		}
		if c.DeriveIndex != int64(i) {
			t.Fatalf("child index mismatch: got %d want %d", c.DeriveIndex, i)
		}
		if seen[c.Addr] {
			t.Fatalf("duplicate child address %s", c.Addr)
		}
		seen[c.Addr] = true
	}
	child3 := dresp.Children[3].Addr

	// 3. 重复派生确定性：同参数再调一次，地址必须完全一致
	dresp2, err := derive.DeriveChildren(&sign.DeriveChildrenReq{ParentAddr: p0.ParentAddr, Count: 5})
	if err != nil {
		t.Fatalf("DeriveChildren #2: %v", err)
	}
	for i := range dresp2.Children {
		if dresp2.Children[i].Addr != dresp.Children[i].Addr {
			t.Fatalf("derivation not deterministic at %d", i)
		}
	}

	// 4. 签名闭环：child:{parent}/3 → 恢复 sender == child3
	to := common.HexToAddress("0x1111111111111111111111111111111111111111")
	tx := types.NewTx(&types.LegacyTx{
		Nonce:    1,
		GasPrice: big.NewInt(1_000_000_000),
		Gas:      21000,
		To:       &to,
		Value:    big.NewInt(12345),
	})
	unsigned, err := tx.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal unsigned: %v", err)
	}

	raw := NewSignRawTxLogic(ctx, svcCtx)
	out, err := raw.SignRawTx(&sign.SignRawTxReq{
		ChainId:    31337,
		KeyRef:     "child:" + p0.ParentAddr + "/3",
		UnsignedTx: unsigned,
	})
	if err != nil {
		t.Fatalf("SignRawTx: %v", err)
	}
	var signed types.Transaction
	if err := signed.UnmarshalBinary(out.SignedTx); err != nil {
		t.Fatalf("unmarshal signed: %v", err)
	}
	from, err := types.Sender(types.LatestSignerForChainID(big.NewInt(31337)), &signed)
	if err != nil {
		t.Fatalf("recover sender: %v", err)
	}
	if from.Hex() != child3 {
		t.Fatalf("recovered sender %s != derived child %s", from.Hex(), child3)
	}
	if signed.Hash().Hex() != out.TxHash {
		t.Fatalf("tx hash mismatch")
	}

	// 5. 不同父的子地址必须互异（BIP44 分层隔离）
	d1, err := derive.DeriveChildren(&sign.DeriveChildrenReq{ParentAddr: p1.ParentAddr, Count: 3})
	if err != nil {
		t.Fatalf("DeriveChildren p1: %v", err)
	}
	for _, c := range d1.Children {
		if seen[c.Addr] {
			t.Fatalf("child of parent1 collides with parent0: %s", c.Addr)
		}
	}

	// 6. 未生成的父地址 / 坏 key_ref 必须拒绝
	if _, err := raw.SignRawTx(&sign.SignRawTxReq{ChainId: 31337, KeyRef: "child:0x0000000000000000000000000000000000000000/0", UnsignedTx: unsigned}); err == nil {
		t.Fatal("missing parent should fail")
	}
	if _, err := raw.SignRawTx(&sign.SignRawTxReq{ChainId: 31337, KeyRef: "bogus", UnsignedTx: unsigned}); err == nil {
		t.Fatal("bad key_ref should fail")
	}
	if _, err := derive.DeriveChildren(&sign.DeriveChildrenReq{ParentAddr: p1.ParentAddr, Count: 0}); err == nil {
		t.Fatal("count=0 should fail")
	}
}

// SignBatch 逐笔委托
func TestSignBatch(t *testing.T) {
	svcCtx := newTestCtx(t)
	ctx := context.Background()
	gen := NewGenerateParentsLogic(ctx, svcCtx)
	resp, err := gen.GenerateParents(&sign.GenerateParentsReq{ChainId: 31337, Count: 1})
	if err != nil {
		t.Fatalf("GenerateParents: %v", err)
	}
	p := resp.Parents[0]

	to := common.HexToAddress("0x2222222222222222222222222222222222222222")
	mk := func(n uint64) []byte {
		tx := types.NewTx(&types.LegacyTx{Nonce: n, GasPrice: big.NewInt(1), Gas: 21000, To: &to, Value: big.NewInt(1)})
		b, _ := tx.MarshalBinary()
		return b
	}
	batch := NewSignBatchLogic(ctx, svcCtx)
	out, err := batch.SignBatch(&sign.SignBatchReq{Items: []*sign.SignRawTxReq{
		{ChainId: 31337, KeyRef: "child:" + p.ParentAddr + "/0", UnsignedTx: mk(0)},
		{ChainId: 31337, KeyRef: "child:" + p.ParentAddr + "/1", UnsignedTx: mk(1)},
	}})
	if err != nil {
		t.Fatalf("SignBatch: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("want 2 signed, got %d", len(out.Items))
	}
	if out.Items[0].TxHash == out.Items[1].TxHash {
		t.Fatal("batch items should have distinct txhash")
	}
}
