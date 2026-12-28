package refund

// Apply 受理流程集成测试（真 PG，本机 cpay_db，与 etc/*.yaml 同 DSN）。
// 数据隔离：pay_id/tx_hash/addr 统一前缀 rf-t-<unixnano>-<seq>，t.Cleanup 清理，不触碰开发数据。
// 覆盖：
//  1. Happy path：CLOSED + ORDER_CLOSED 回执 + 地址未释放 → PENDING 落库；State→(false,PENDING)
//  2. 幂等：重复申请返回已有单（idempotent=true）
//  3. 换单重用 nonce → (merchant_id,nonce) 唯一键拒绝（签名重放）
//  4. 签名者非原支付者 / payer 不符 / 订单号不一致 → 拒绝
//  5. 资格负例：EXPIRED 单 / 地址已释放 / 签名过期 → 拒绝
import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"math/big"
	"testing"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/eip712"
	"coin-pay/service/api_svr/internal/deps"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

// anvil key0（测试签名者=原支付者）与 key1（负例：非原支付者）
var (
	payerKey, _    = crypto.HexToECDSA("ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80")
	attackerKey, _ = crypto.HexToECDSA("59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d")
	payerAddr      = crypto.PubkeyToAddress(payerKey.PublicKey)
	attackerAddr   = crypto.PubkeyToAddress(attackerKey.PublicKey)
)

var seq int64 // 同纳秒多次建 fixture 的尾部计数（uk tx_hash/addr/nonce 防撞）

const merchantID = 990001

func newTestDeps(t *testing.T) (*deps.Deps, *repo.Repos, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(postgres.Open(testDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	q := query.Use(db)
	repos := repo.New(db, q)
	return deps.New(q, repos, nil, nil, nil, nil, nil), repos, db
}

type fixture struct {
	payID string
	order string
	pool  *model.AddressPoolTab
}

// makeFixture 晚付异常标准形态：CLOSED + ORDER_CLOSED 回执（review=1）+ BOUND 地址。
// status 传 EXPIRED 构造"缓冲期未到"负例（此时不建回执）
func makeFixture(t *testing.T, repos *repo.Repos, db *gorm.DB, status string) fixture {
	t.Helper()
	seq++
	pfx := fmt.Sprintf("rf-t-%d-%d", time.Now().UnixNano(), seq)
	ctx := context.Background()
	token := common.HexToAddress(fmt.Sprintf("0x%040x", seq+0x1000)).Hex()

	pool := &model.AddressPoolTab{
		ChainID: 31337, DeriveIndex: time.Now().UnixNano()%1_000_000 + seq,
		Addr:    common.HexToAddress(fmt.Sprintf("0x%039x%02x", seq, 0xa0)).Hex(),
		BatchNo: "rf-test", Status: consts.AddrBound, BoundPayID: pfx + "-pay",
		Balance: "0", NativeBalance: "0",
	}
	pay := &model.PaymentsTab{
		PayID: pfx + "-pay", MerchantID: merchantID, MerchantOrderNo: pfx + "-order",
		IdemKey: pfx, ChainID: 31337, TokenAddr: token,
		ExpectedAmount: "1", PaidAmount: "0", DepositAddr: pool.Addr, // numeric 列空串 PG 不认
	}
	t.Cleanup(func() {
		_ = db.WithContext(ctx).Exec("DELETE FROM refund_tab WHERE pay_id = ?", pay.PayID)
		_ = db.WithContext(ctx).Exec("DELETE FROM tx_receipt_tab WHERE bound_pay_id = ?", pay.PayID)
		_ = db.WithContext(ctx).Exec("DELETE FROM payments_tab WHERE pay_id = ?", pay.PayID)
		_ = db.WithContext(ctx).Exec("DELETE FROM address_pool_tab WHERE addr = ?", pool.Addr)
	})
	_ = ctx

	if err := repos.Address.Create(ctx, pool); err != nil {
		t.Fatalf("create pool: %v", err)
	}
	pay.AddressID = pool.ID
	pay.Status = status
	if status == consts.PayStatusClosed {
		closedAt := time.Now().Add(-time.Minute)
		pay.ClosedAt = &closedAt
	}
	if err := repos.Payment.Create(ctx, pay); err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if status == consts.PayStatusClosed {
		tx := &model.TxReceiptTab{
			ChainID: 31337, TxHash: fmt.Sprintf("0x%064x", time.Now().UnixNano()+seq),
			FromAddr: payerAddr.Hex(), ToAddr: pool.Addr, TokenAddr: token,
			Amount: "0.5", Status: consts.ReceiptMismatch, ReviewFlag: consts.ReviewPending,
			MismatchReason: consts.MismatchOrderClosed, BoundPayID: pay.PayID,
		}
		if err := repos.Receipt.Create(ctx, tx); err != nil {
			t.Fatalf("create receipt: %v", err)
		}
	}
	return fixture{payID: pay.PayID, order: pay.MerchantOrderNo, pool: pool}
}

// signRefund 以指定私钥对退款参数做 EIP-712 签名（复用 common/eip712 构造，模拟钱包 v=27/28）
func signRefund(t *testing.T, key *ecdsa.PrivateKey, chainID int64, f fixture, orderNo, nonce string, ts int64) string {
	t.Helper()
	nonceBig, _ := new(big.Int).SetString(nonce, 10)
	msg := &eip712.RefundMessage{
		MerchantID: merchantID, MerchantOrderNo: orderNo, PayID: f.payID,
		Payer: payerAddr, Nonce: nonceBig,
		Timestamp: ts, CoinPayRefund: true,
	}
	sighash, err := eip712.RefundSighash(chainID, msg)
	if err != nil {
		t.Fatalf("sighash: %v", err)
	}
	sig, err := crypto.Sign(sighash, key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	raw := make([]byte, 65)
	copy(raw, sig)
	raw[64] += 27
	return "0x" + common.Bytes2Hex(raw)
}

func applyReq(f fixture, nonce string, ts int64, sig string) *ApplyInput {
	return &ApplyInput{
		MerchantID: merchantID, MerchantOrderNo: f.order, PayID: f.payID,
		Payer: payerAddr.Hex(), Nonce: nonce, Timestamp: ts,
		CoinPayRefund: true, Signature: sig,
	}
}

func TestApply_HappyPath_And_Idempotent(t *testing.T) {
	d, repos, db := newTestDeps(t)
	f := makeFixture(t, repos, db, consts.PayStatusClosed)
	ctx := context.Background()

	ts := time.Now().Unix()
	sig := signRefund(t, payerKey, 31337, f, f.order, "9900001", ts)

	row, idem, err := Apply(ctx, d, applyReq(f, "9900001", ts, sig))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if idem {
		t.Fatal("首次申请不应幂等命中")
	}
	if row.Status != consts.RefundPending || row.Amount != "0.500000000000000000" {
		t.Fatalf("status=%s amount=%s, want PENDING/0.500000000000000000（回执 numeric(36,18) 归一口径）", row.Status, row.Amount)
	}
	if row.PayerAddr != payerAddr.Hex() || row.RefundNo != consts.RefundNoPrefix+f.payID {
		t.Fatalf("payer=%s no=%s", row.PayerAddr, row.RefundNo)
	}

	// State：已申请 → refundable=false, refund_status=PENDING
	refundable, status, err := State(ctx, repos, f.payID)
	if err != nil || refundable || status != consts.RefundPending {
		t.Fatalf("state: refundable=%v status=%s err=%v", refundable, status, err)
	}

	// 重复申请：幂等命中已有单
	row2, idem2, err := Apply(ctx, d, applyReq(f, "9900001", ts, sig))
	if err != nil || !idem2 || row2.RefundNo != row.RefundNo {
		t.Fatalf("idempotent re-apply: row2=%v idem=%v err=%v", row2, idem2, err)
	}
}

func TestApply_NonceReplayRejected(t *testing.T) {
	d, repos, db := newTestDeps(t)
	f1 := makeFixture(t, repos, db, consts.PayStatusClosed)
	f2 := makeFixture(t, repos, db, consts.PayStatusClosed)
	ctx := context.Background()

	ts := time.Now().Unix()
	sig1 := signRefund(t, payerKey, 31337, f1, f1.order, "9900002", ts)
	if _, _, err := Apply(ctx, d, applyReq(f1, "9900002", ts, sig1)); err != nil {
		t.Fatalf("apply f1: %v", err)
	}
	// 同 nonce 申请另一支付单：uk (merchant_id, nonce) 拒绝
	sig2 := signRefund(t, payerKey, 31337, f2, f2.order, "9900002", ts)
	if _, _, err := Apply(ctx, d, applyReq(f2, "9900002", ts, sig2)); err == nil {
		t.Fatal("nonce 重放应被唯一键拒绝")
	}
}

func TestApply_SignerMustBeOriginalPayer(t *testing.T) {
	d, repos, db := newTestDeps(t)
	f := makeFixture(t, repos, db, consts.PayStatusClosed)
	ctx := context.Background()
	ts := time.Now().Unix()

	// 签名者 ≠ 原支付者
	sig := signRefund(t, attackerKey, 31337, f, f.order, "9900003", ts)
	if _, _, err := Apply(ctx, d, applyReq(f, "9900003", ts, sig)); err == nil {
		t.Fatal("非原支付者签名应拒绝")
	}

	// 签名者正确但 payer 入参换成别人
	sig2 := signRefund(t, payerKey, 31337, f, f.order, "9900004", ts)
	req := applyReq(f, "9900004", ts, sig2)
	req.Payer = attackerAddr.Hex()
	if _, _, err := Apply(ctx, d, req); err == nil {
		t.Fatal("payer 与原支付者不一致应拒绝")
	}

	// 消息字段与支付单不一致（订单号）
	sig3 := signRefund(t, payerKey, 31337, f, "OTHER-ORDER", "9900005", ts)
	if _, _, err := Apply(ctx, d, applyReq(f, "9900005", ts, sig3)); err == nil {
		t.Fatal("订单号不一致应拒绝")
	}
}

func TestApply_EligibilityNegatives(t *testing.T) {
	d, repos, db := newTestDeps(t)
	ctx := context.Background()
	ts := time.Now().Unix()

	// EXPIRED（缓冲期内，未终态）：不是退款场景
	fExp := makeFixture(t, repos, db, consts.PayStatusExpired)
	sigExp := signRefund(t, payerKey, 31337, fExp, fExp.order, "9900006", ts)
	if _, _, err := Apply(ctx, d, applyReq(fExp, "9900006", ts, sigExp)); err == nil {
		t.Fatal("EXPIRED 单应拒绝")
	}

	// 地址已释放（FREE + 解绑）
	fRel := makeFixture(t, repos, db, consts.PayStatusClosed)
	if _, err := repos.Address.Release(ctx, fRel.pool.ID, fRel.payID); err != nil {
		t.Fatalf("release: %v", err)
	}
	sigRel := signRefund(t, payerKey, 31337, fRel, fRel.order, "9900007", ts)
	if _, _, err := Apply(ctx, d, applyReq(fRel, "9900007", ts, sigRel)); err == nil {
		t.Fatal("地址已释放应拒绝")
	}
	// State：无申请且不可退 → refundable=false
	if refundable, status, err := State(ctx, repos, fRel.payID); err != nil || refundable || status != "" {
		t.Fatalf("state released: refundable=%v status=%q err=%v", refundable, status, err)
	}

	// 签名过期（timestamp 超窗）
	fOld := makeFixture(t, repos, db, consts.PayStatusClosed)
	sigOld := signRefund(t, payerKey, 31337, fOld, fOld.order, "9900008", ts)
	if _, _, err := Apply(ctx, d, applyReq(fOld, "9900008", ts-eip712.SigMaxAgeSec-10, sigOld)); err == nil {
		t.Fatal("过期签名应拒绝")
	}
}
