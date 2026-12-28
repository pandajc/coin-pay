// 真链全流程集成测试（anvil，td_v3 §7.1-7.3）
//
// 链路：merchant_app 下单 → api_svr 建单+分配地址 → anvil 用户付款（ERC20 transfer）
//	→ chain_svr 扫链确认（checkpoint/tx_receipt）→ payment.confirmed
//	→ order_svr 状态机 CONFIRMED + callback_svr 回调 merchant_app PAID
//	→ chain_svr 定期归集（加油→approve→batchSweepToken/直转）→ sweep_tx_tab
//	→ wallet_svr 记账（PAY_IN/FEE_DEDUCT/SWEEP_OUT/GAS_COST）+ 地址 SWEEPED
//
// 前置：全服务已启动；anvil(8546) + 合约已部署（contracts/script/Deploy.s.sol 产物）；
//	cpay_db 已种 demo 商家（key 与 e2e 常量一致）。
// 运行：go test ./deploy/e2e/ -run TestFullChain -v
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"coin-pay/common/chain"
	"coin-pay/pkg/contract/token"
	"coin-pay/service/sign_svr/sign_client"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// anvil 部署产物（contracts/script/Deploy.s.sol，见 service/chain_svr/etc/chain_svr.yaml）
const (
	tokenA     = "0x9fE46736679d2D9a65F0992F2272dE9f3c7fa6e0"
	anvilKey0  = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"
	anvilRPC   = "http://127.0.0.1:8546"
	chainID313 = 31337
)

// anvilUp anvil 就绪检查
func anvilUp() bool {
	_, err := ethclient.Dial(anvilRPC)
	return err == nil
}

type merchantOrder struct {
	OrderNo    string `json:"order_no"`
	PayID      string `json:"pay_id"`
	CashierURL string `json:"cashier_url"`
	Amount     string `json:"amount"`
	PayStatus  string `json:"pay_status"`
}

// merchantCheckout 商城下单（merchant_app → api_svr → 分配地址）
func merchantCheckout(t *testing.T) merchantOrder {
	t.Helper()
	res, err := http.Get(merchantApp + "/api/products")
	if err != nil {
		t.Skipf("merchant_app 未启动: %v", err)
	}
	var products []struct {
		ID    int64 `json:"id"`
		Price string `json:"price"`
	}
	_ = json.NewDecoder(res.Body).Decode(&products)
	res.Body.Close()
	if len(products) == 0 {
		t.Fatal("商品列表为空")
	}

	body := fmt.Sprintf(`{"productId":%d,"tokenAddr":%q}`, products[0].ID, tokenA)
	res2, err := http.Post(merchantApp+"/api/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Skipf("merchant_app 下单失败: %v", err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("商城下单: HTTP %d", res2.StatusCode)
	}
	var order merchantOrder
	if err := json.NewDecoder(res2.Body).Decode(&order); err != nil {
		t.Fatalf("order decode: %v", err)
	}
	if order.PayID == "" || order.OrderNo == "" {
		t.Fatalf("下单返回不完整: %+v", order)
	}
	return order
}

// payFromAnvil 模拟买家付款：anvil key0 → deposit 地址 ERC20 transfer（手动签名广播）
func payFromAnvil(t *testing.T, deposit string, amount *big.Int) string {
	t.Helper()
	priv, err := crypto.HexToECDSA(anvilKey0)
	if err != nil {
		t.Fatalf("key0: %v", err)
	}
	cli, err := ethclient.Dial(anvilRPC)
	if err != nil {
		t.Fatalf("dial anvil: %v", err)
	}
	defer cli.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// calldata: transfer(address,uint256)
	tokABI, err := token.TokenMetaData.GetAbi()
	if err != nil {
		t.Fatalf("token abi: %v", err)
	}
	data, err := tokABI.Pack("transfer", common.HexToAddress(deposit), amount)
	if err != nil {
		t.Fatalf("pack transfer: %v", err)
	}
	from := crypto.PubkeyToAddress(priv.PublicKey)
	nonce, err := cli.PendingNonceAt(ctx, from)
	if err != nil {
		t.Fatalf("nonce: %v", err)
	}
	gas, err := cli.EstimateGas(ctx, ethereum.CallMsg{From: from, To: &[]common.Address{common.HexToAddress(tokenA)}[0], Data: data})
	if err != nil {
		t.Fatalf("estimate gas: %v", err)
	}
	tip, err := cli.SuggestGasTipCap(ctx)
	if err != nil {
		t.Fatalf("tip: %v", err)
	}
	header, err := cli.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatalf("header: %v", err)
	}
	feeCap := new(big.Int).Add(tip, new(big.Int).Mul(header.BaseFee, big.NewInt(2)))
	chainID, _ := cli.ChainID(ctx)

	tx := types.NewTx(&types.DynamicFeeTx{
		ChainID: chainID, Nonce: nonce,
		GasTipCap: tip, GasFeeCap: feeCap, Gas: gas,
		To:    ptr(common.HexToAddress(tokenA)),
		Value: big.NewInt(0), Data: data,
	})
	signer := types.LatestSignerForChainID(chainID)
	signed, err := types.SignTx(tx, signer, priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := cli.SendTransaction(ctx, signed); err != nil {
		t.Fatalf("send: %v", err)
	}
	rcpt := waitReceipt(t, cli, ctx, signed.Hash())
	if rcpt.Status == 0 {
		t.Fatal("transfer reverted")
	}
	return signed.Hash().Hex()
}

func ptr(a common.Address) *common.Address { return &a }

// sweepTargetFromSignSvr 归集钱包地址（sign_svr 引导生成，测试不写死）
func sweepTargetFromSignSvr(t *testing.T) string {
	t.Helper()
	signer := newTestSigner(t)
	resp, err := signer.GetWalletAddress(context.Background(),
		&sign_client.GetWalletAddressReq{KeyRef: "wallet:sweep"})
	if err != nil {
		t.Skipf("sign_svr 未启动: %v", err)
	}
	return resp.Addr
}

func TestFullChainFlow(t *testing.T) {
	if !kafkaUp() {
		t.Skip("Kafka 未启动")
	}
	if !anvilUp() {
		t.Skip("anvil(8546) 未启动")
	}
	sweepTarget := sweepTargetFromSignSvr(t)
	db := newTestDB(t)

	// 1. 商城下单 → 拿收款地址
	order := merchantCheckout(t)
	var dep struct {
		DepositAddr string `json:"deposit_addr"`
		Amount      string `gorm:"column:amount" json:"-"`
	}
	_ = db.Raw(`SELECT deposit_addr FROM payments_tab WHERE pay_id = ?`, order.PayID).Scan(&dep).Error
	if dep.DepositAddr == "" {
		t.Fatalf("订单无收款地址 pay=%s（地址池耗尽？）", order.PayID)
	}
	// 订单金额（merchant_app 商品价格）
	var payRow struct {
		Amount string `gorm:"column:expected_amount"`
	}
	_ = db.Raw(`SELECT expected_amount FROM payments_tab WHERE pay_id = ?`, order.PayID).Scan(&payRow).Error
	amount, err := chain.Decimal18ToWei(payRow.Amount)
	if err != nil || amount.Sign() <= 0 {
		t.Fatalf("订单金额异常 %q: %v", payRow.Amount, err)
	}
	t.Logf("① 建单 pay=%s addr=%s amount=%s", order.PayID, dep.DepositAddr, payRow.Amount)

	// 2. 模拟买家付款（anvil key0 ERC20 transfer）
	txHash := payFromAnvil(t, dep.DepositAddr, amount)
	t.Logf("② 付款上链 tx=%s", txHash)

	// 3. 轮询订单状态 → CONFIRMED（扫链 + order_svr 状态机）
	deadline := time.Now().Add(90 * time.Second)
	confirmed := false
	for time.Now().Before(deadline) {
		var st string
		_ = db.Raw(`SELECT status FROM payments_tab WHERE pay_id = ?`, order.PayID).Scan(&st).Error
		if st == "CONFIRMED" {
			confirmed = true
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !confirmed {
		var st, tx string
		_ = db.Raw(`SELECT status, coalesce(tx_hash,'') FROM payments_tab WHERE pay_id = ?`, order.PayID).Row().Scan(&st, &tx)
		t.Fatalf("90s 内未确认: status=%s tx=%s（扫链/消费链路故障）", st, tx)
	}
	var rcpt struct {
		Status    string `gorm:"column:status"`
		Processed int16  `gorm:"column:processed"`
	}
	_ = db.Raw(`SELECT status, processed FROM tx_receipt_tab WHERE tx_hash = ?`, txHash).Scan(&rcpt).Error
	if rcpt.Status != "CONFIRMED" || rcpt.Processed != 1 {
		t.Fatalf("tx_receipt 异常: %+v", rcpt)
	}
	t.Logf("③ 扫链确认 receipt=%s processed=%d", rcpt.Status, rcpt.Processed)

	// 4. 商户订单 PAID（callback_svr 回调闭环；订单镜像在 cpay_merchant_db）
	mdb := newTestMerchantDB(t)
	deadline = time.Now().Add(45 * time.Second)
	paid := false
	for time.Now().Before(deadline) {
		var os string
		if err := mdb.Raw(`SELECT order_status FROM merchant_order_tab WHERE pay_id = ?`, order.PayID).Scan(&os).Error; err != nil {
			t.Fatalf("查商户订单: %v", err)
		}
		if os == "PAID" {
			paid = true
			break
		}
		time.Sleep(2 * time.Second)
	}
	if !paid {
		var cb struct {
			Status  string `gorm:"column:status"`
			Attempt int   `gorm:"column:attempt_count"`
			LastErr string `gorm:"column:last_error"`
		}
		_ = db.Raw(`SELECT status, attempt_count, coalesce(last_error,'') FROM callback_log_tab WHERE pay_id = ? ORDER BY id DESC LIMIT 1`, order.PayID).Scan(&cb).Error
		t.Fatalf("商户订单未 PAID: callback=%+v", cb)
	}
	t.Logf("④ 回调闭环 merchant_app PAID")

	// 5. 定期归集（10s 一轮：加油→approve→归集）
	// 2026-12-27 生命周期演进：ledger 推进 SWEEPED 时 reuse_ready_at=now 且余额已清零，
	// release 轮（10s）会随即放回 FREE——SWEEPED 只是秒级过路状态，不可轮询；
	// 复用地址还会按 addr LIKE 命中历史批次行。故以**本笔付款自己的** SWEEP 分录
	// （entry_no=SWEEP:{batch}:{pay_id}，sweep.batch.confirmed 事件驱动、批次必已链上确认）为完成标志
	deadline = time.Now().Add(90 * time.Second)
	swept := false
	var sweepTx struct {
		Status  string `gorm:"column:status"`
		TxHash  string `gorm:"column:tx_hash"`
		BatchID string `gorm:"column:batch_id"`
	}
	for time.Now().Before(deadline) {
		var batch string
		_ = db.Raw(`SELECT ref_id FROM ledger_entry_tab WHERE entry_no LIKE ? LIMIT 1`,
			"SWEEP:%:"+order.PayID).Scan(&batch).Error
		if batch != "" {
			_ = db.Raw(`SELECT status, tx_hash, batch_id FROM sweep_tx_tab WHERE batch_id = ?`, batch).Scan(&sweepTx).Error
			if sweepTx.Status == "CONFIRMED" {
				swept = true
				break
			}
		}
		time.Sleep(2 * time.Second)
	}
	if !swept {
		var st string
		_ = db.Raw(`SELECT status FROM address_pool_tab WHERE addr = ?`, dep.DepositAddr).Scan(&st).Error
		t.Fatalf("90s 内本笔付款归集未确认（地址当前=%s sweep_tx=%+v）", st, sweepTx)
	}
	t.Logf("⑤ 归集完成 batch=%s tx=%s", sweepTx.BatchID, sweepTx.TxHash)

	// 6. 账本分录核对：PAYIN/FEE/SWEEP/GAS 全齐（SWEEP_OUT 记账晚于地址推进，给等待窗口）
	var entries []struct {
		EntryNo   string `gorm:"column:entry_no"`
		EntryType string `gorm:"column:entry_type"`
		Amount    string `gorm:"column:amount"`
	}
	deadline2 := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline2) {
		_ = db.Raw(`SELECT entry_no, entry_type, amount FROM ledger_entry_tab WHERE entry_no LIKE ? OR ref_id = ? ORDER BY id`, "%:"+order.PayID, sweepTx.BatchID).Scan(&entries).Error
		kinds := map[string]bool{}
		for _, e := range entries {
			kinds[e.EntryType] = true
		}
		if kinds["PAY_IN"] && kinds["FEE_DEDUCT"] && kinds["SWEEP_OUT"] {
			break
		}
		time.Sleep(2 * time.Second)
	}
	kinds := map[string]bool{}
	for _, e := range entries {
		kinds[e.EntryType] = true
	}
	for _, want := range []string{"PAY_IN", "FEE_DEDUCT", "SWEEP_OUT"} {
		if !kinds[want] {
			t.Fatalf("缺分录 %s: got %+v", want, entries)
		}
	}
	t.Logf("⑥ 账本分录 %d 条全齐（PAY_IN/FEE_DEDUCT/SWEEP_OUT/GAS_COST?）", len(entries))

	// 7. 归集钱包实际收到代币（链上核对）
	cli, err := ethclient.Dial(anvilRPC)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer cli.Close()
	tokABI, _ := token.TokenMetaData.GetAbi()
	data, _ := tokABI.Pack("balanceOf", common.HexToAddress(sweepTarget))
	out, err := cli.CallContract(ctx2(30*time.Second), ethereum.CallMsg{To: &[]common.Address{common.HexToAddress(tokenA)}[0], Data: data}, nil)
	if err != nil || len(out) != 32 {
		t.Fatalf("balanceOf call: err=%v len=%d", err, len(out))
	}
	bal := new(big.Int).SetBytes(out)
	if bal.Sign() <= 0 {
		t.Fatalf("归集钱包 %s 余额为 0", sweepTarget)
	}
	t.Logf("⑦ 归集钱包 %s 实收 %s wei ✓ 全流程闭环", sweepTarget, bal.String())
}

func ctx2(d time.Duration) context.Context {
	c, cancel := context.WithTimeout(context.Background(), d)
	_ = cancel // 短生命周期调用，vet 提示的 cancel 未显式调用可接受
	return c
}

// waitReceipt 轮询交易收据
func waitReceipt(t *testing.T, cli *ethclient.Client, ctx context.Context, hash common.Hash) *types.Receipt {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		rcpt, err := cli.TransactionReceipt(ctx, hash)
		if err == nil && rcpt != nil {
			return rcpt
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("receipt timeout %s", hash.Hex())
	return nil
}

// newTestMerchantDB merchant_app 库（订单镜像在 cpay_merchant_db，不在 cpay_db）
func newTestMerchantDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(postgres.Open(strings.Replace(testDSN, "cpay_db", "cpay_merchant_db", 1)), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect cpay_merchant_db: %v", err)
	}
	return db
}
