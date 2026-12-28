package ledger

// Ledger 集成测试（真 PG，本机 cpay_db，与 etc/*.yaml 同 DSN）。
// 覆盖（D4）：
//  1. GenerateSettlementBatches：pending 流转 Available + GENERATED 批次（含手续费汇总口径）
//     与冻结检查联动（当日对账不平账 → 跳过生成）
//  2. RefundBookingRound：REFUND_IN（ORDER_CLOSED 回执入账）+ REFUND_OUT（退款出金）双段分录，
//     entry_no 幂等重入
// 数据隔离：merchant/token/pay/tx 统一前缀 lg-t-<unixnano>，t.Cleanup 清理，不触碰开发数据。
import (
	"context"
	"fmt"
	"testing"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/service/wallet_svr/internal/config"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

type ledgerTestEnv struct {
	db         *gorm.DB
	q          *query.Query
	repos      *repo.Repos
	lg         *Ledger
	pfx        string
	token      string // currency 口径（每测试唯一，平台账户随 token 隔离）
	merchantID int64  // mustMerchant 写入，cleanup 用
}

func newLedgerEnv(t *testing.T) *ledgerTestEnv {
	t.Helper()
	db, err := gorm.Open(postgres.Open(testDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	q := query.Use(db)
	repos := repo.New(db, q)
	env := &ledgerTestEnv{
		db: db, q: q, repos: repos,
		lg:  New(config.Config{}, q, db, nil, repos), // broker=nil（结算批次事件发布跳过）
		pfx: fmt.Sprintf("lg-t-%d", time.Now().UnixNano()),
	}
	env.token = "0xtok" + env.pfx[5:] // currency=token 合约地址口径
	t.Cleanup(func() {
		db.Exec(`DELETE FROM ledger_entry_tab WHERE entry_no LIKE '%'||?||'%' OR ref_id LIKE ?||'%'`, env.pfx, env.pfx)
		db.Exec(`DELETE FROM ledger_account_tab WHERE currency = ?`, env.token)
		db.Exec(`DELETE FROM settlement_batch_tab WHERE merchant_id = ?`, env.merchantID)
		db.Exec(`DELETE FROM merchant_tab WHERE api_key LIKE ?`, env.pfx+"%")
		db.Exec(`DELETE FROM tx_receipt_tab WHERE tx_hash LIKE ?`, "%"+env.pfx+"%")
		db.Exec(`DELETE FROM refund_tab WHERE pay_id LIKE ?`, env.pfx+"%")
	})
	return env
}

func (e *ledgerTestEnv) mustMerchant(t *testing.T, feeRate string) *model.MerchantTab {
	t.Helper()
	m := &model.MerchantTab{
		MerchantCode: e.pfx, Name: "ledger-test", APIKey: e.pfx + "-key",
		APISecretEnc: "enc", CallbackURL: "http://cb.local", FeeRate: feeRate,
		PayoutAddr: "0xpayout" + e.pfx[5:],
	}
	if err := e.db.Create(m).Error; err != nil {
		t.Fatalf("seed merchant: %v", err)
	}
	e.merchantID = m.ID
	return m
}

// ---- 1. 结算批次生成 ----

// pending=10 + FEE_DEDUCT 借条目 0.05（fee_rate 不参与批次口径，fee=条目汇总）→
// 批次 total=10.05 fee=0.05 net=10；pending 清零，available=10
func TestGenerateSettlementBatches(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	m := e.mustMerchant(t, "0.005")

	merchantAcct := e.mustAccount(t, m.ID, consts.AcctMerchant, "10")
	// 手续费条目：FEE_DEDUCT 借（SumMerchantFee 汇总口径）
	e.mustEntry(t, "FEE:"+e.pfx, merchantAcct.ID, m.ID, consts.DirectionDebit, "0.05", consts.EntryFeeDeduct)

	if err := e.lg.GenerateSettlementBatches(ctx); err != nil {
		t.Fatalf("GenerateSettlementBatches: %v", err)
	}

	var batch model.SettlementBatchTab
	if err := e.db.Where("merchant_id = ?", m.ID).First(&batch).Error; err != nil {
		t.Fatalf("load batch: %v", err)
	}
	if batch.Status != consts.BatchGenerated ||
		!numEq(t, batch.TotalAmount, "10.05") || !numEq(t, batch.FeeAmount, "0.05") ||
		!numEq(t, batch.NetAmount, "10") {
		t.Fatalf("batch=%+v, want GENERATED/10.05/0.05/10", batch)
	}
	got := e.getAccount(t, merchantAcct.ID)
	if !numEq(t, got.PendingBalance, "0") || !numEq(t, got.AvailableBalance, "10") {
		t.Fatalf("acct pending=%s available=%s, want 0/10", got.PendingBalance, got.AvailableBalance)
	}
}

// numEq 金额数值等值比较（NUMERIC(36,18) 回读为 18 位小数字符串，字面量口径不同）
func numEq(t *testing.T, got, want string) bool {
	t.Helper()
	g, err := chain.Decimal18ToWei(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	w, err := chain.Decimal18ToWei(want)
	if err != nil {
		t.Fatalf("parse %q: %v", want, err)
	}
	return g.Cmp(w) == 0
}

// 冻结检查：当日有 balanced=false 对账结果 → 跳过批次生成（td_v3 §4.9）
func TestGenerateSettlementBatchesFrozen(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	m := e.mustMerchant(t, "0.005")
	e.mustAccount(t, m.ID, consts.AcctMerchant, "10")
	if err := e.repos.Reconcile.Insert(ctx, &model.ReconcileResultTab{
		Balanced: false, DebitTotal: "1", CreditTotal: "2", NegativeAccounts: 1,
	}); err != nil {
		t.Fatalf("seed reconcile: %v", err)
	}
	t.Cleanup(func() { e.db.Exec(`DELETE FROM reconcile_result_tab WHERE debit_total = '1' AND credit_total = '2'`) })

	if err := e.lg.GenerateSettlementBatches(ctx); err != nil {
		t.Fatalf("GenerateSettlementBatches: %v", err)
	}
	var cnt int64
	e.db.Model(&model.SettlementBatchTab{}).Where("merchant_id = ?", m.ID).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("不平账当日仍生成 %d 个批次, want 0", cnt)
	}
}

// ---- 2. 退款记账 ----

// ORDER_CLOSED 回执 + CONFIRMED 退款单 → REFUND_IN（借 transit/贷 payable）+
// REFUND_OUT（借 payable/贷 refund wallet）4 条分录；重入不重复
func TestRefundBookingRound(t *testing.T) {
	e := newLedgerEnv(t)
	ctx := context.Background()
	e.mustMerchant(t, "0.005")
	payID := e.pfx + "-pay"
	txHash := "0xtx" + e.pfx[5:]

	if err := e.q.TxReceiptTab.WithContext(ctx).Create(&model.TxReceiptTab{
		ChainID: 31337, TxHash: txHash, LogIndex: 0, BlockNumber: 1, BlockHash: "0xb",
		TxIndex: 0, FromAddr: "0xpayer", ToAddr: "0xdep" + e.pfx[5:],
		TokenAddr: e.token, Amount: "2.5", Status: consts.ReceiptMismatch,
		BoundPayID: payID, MismatchReason: consts.MismatchOrderClosed, ReviewFlag: consts.ReviewPending,
	}); err != nil {
		t.Fatalf("seed receipt: %v", err)
	}
	if err := e.repos.Refund.Create(ctx, &model.RefundTab{
		PayID: payID, RefundNo: consts.RefundNoPrefix + payID, MerchantID: 99003,
		PayerAddr: "0xpayer", TokenAddr: e.token, Amount: "2.5",
		Status: consts.RefundConfirmed, RefundTxHash: "0xrf" + e.pfx[5:],
	}); err != nil {
		t.Fatalf("seed refund: %v", err)
	}

	if err := e.lg.RefundBookingRound(ctx); err != nil {
		t.Fatalf("RefundBookingRound: %v", err)
	}

	// REFUND_IN：借 DEPOSIT_TRANSIT / 贷 REFUND_PAYABLE
	e.mustEntryAmount(t, consts.EntryNoRefundIn+txHash, consts.AcctDepositTransit, consts.DirectionDebit, "2.5")
	e.mustEntryAmount(t, consts.EntryNoRefundIn+txHash, consts.AcctRefundPayable, consts.DirectionCredit, "2.5")
	// REFUND_OUT：借 REFUND_PAYABLE / 贷 REFUND_WALLET
	e.mustEntryAmount(t, consts.EntryNoRefundOut+payID, consts.AcctRefundPayable, consts.DirectionDebit, "2.5")
	e.mustEntryAmount(t, consts.EntryNoRefundOut+payID, consts.AcctRefundWallet, consts.DirectionCredit, "2.5")

	// 回执记账书签置位
	var rc model.TxReceiptTab
	if err := e.db.Where("tx_hash = ?", txHash).First(&rc).Error; err != nil || rc.Processed != 1 {
		t.Fatalf("receipt processed=%d err=%v, want 1", rc.Processed, err)
	}

	// 重入幂等：分录数不翻倍
	if err := e.lg.RefundBookingRound(ctx); err != nil {
		t.Fatalf("re-entry: %v", err)
	}
	var cnt int64
	e.db.Model(&model.LedgerEntryTab{}).
		Where("entry_no IN ?", []string{consts.EntryNoRefundIn + txHash, consts.EntryNoRefundOut + payID}).
		Count(&cnt)
	if cnt != 4 {
		t.Fatalf("entries=%d, want 4（重入不重复）", cnt)
	}
}

// ---- helpers ----

func (e *ledgerTestEnv) mustAccount(t *testing.T, merchantID int64, acctType int16, pending string) *model.LedgerAccountTab {
	t.Helper()
	a := &model.LedgerAccountTab{
		MerchantID: merchantID, AccountType: acctType, Currency: e.token,
		PendingBalance: pending, AvailableBalance: "0", SettledBalance: "0",
	}
	if err := e.db.Create(a).Error; err != nil {
		t.Fatalf("seed account: %v", err)
	}
	return a
}

func (e *ledgerTestEnv) mustEntry(t *testing.T, entryNo string, accountID, merchantID int64, dir int16, amount, entryType string) {
	t.Helper()
	if err := e.db.Create(&model.LedgerEntryTab{
		EntryNo: entryNo, AccountID: accountID, MerchantID: merchantID,
		Direction: dir, Amount: amount, BalanceAfter: "0",
		EntryType: entryType, RefType: "PAYMENT", RefID: e.pfx,
		OccurredAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("seed entry %s: %v", entryNo, err)
	}
}

func (e *ledgerTestEnv) mustEntryAmount(t *testing.T, entryNo string, acctType int16, dir int16, want string) {
	t.Helper()
	var row model.LedgerEntryTab
	err := e.db.Where("entry_no = ? AND direction = ? AND account_id IN (SELECT id FROM ledger_account_tab WHERE account_type = ? AND currency = ?)",
		entryNo, dir, acctType, e.token).First(&row).Error
	if err != nil {
		t.Fatalf("entry %s (type=%d dir=%d): %v", entryNo, acctType, dir, err)
	}
	if !numEq(t, row.Amount, want) {
		t.Fatalf("entry %s amount=%s, want %s", entryNo, row.Amount, want)
	}
}

func (e *ledgerTestEnv) getAccount(t *testing.T, id int64) *model.LedgerAccountTab {
	t.Helper()
	var a model.LedgerAccountTab
	if err := e.db.Where("id = ?", id).First(&a).Error; err != nil {
		t.Fatalf("load account: %v", err)
	}
	return &a
}
