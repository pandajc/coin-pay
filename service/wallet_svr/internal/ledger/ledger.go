// Package ledger 复式账本（td_v3 §4.8/§4.10）+ 归集结果落地 + 退款记账
//
// 事件驱动（2026-12-21 架构：chain_svr 判定与执行，wallet_svr 管账与地址）：
//
//	消费 payment.confirmed（组 wallet_svr）：
//	  PAY_IN      借 DEPOSIT_TRANSIT(6) / 贷 MERCHANT(1).pending   paid_amount
//	  FEE_DEDUCT  借 MERCHANT(1).pending / 贷 FEE_INCOME(3)        fee = floor(paid × fee_rate)
//	消费 sweep.batch.confirmed（组 wallet_svr-addr）：
//	  地址 BOUND→SWEEPED + reuse_ready_at（地址池唯一写者是 wallet_svr）
//	  SWEEP_OUT   借 AGGREGATE(5) / 贷 DEPOSIT_TRANSIT(6)          每地址归集额
//	  GAS_COST    借 EXPENSE_GAS(4) / 贷 GAS_STATION(7)            批次实耗 gas（平台承担）
//
// 退款记账轮（RefundBookingRound，cron 兜底式拉取——记账是最终一致，无需事件链路）：
//
//	REFUND_IN   借 DEPOSIT_TRANSIT(6) / 贷 REFUND_PAYABLE(8)     晚付到账（ORDER_CLOSED 回执）
//	REFUND_OUT  借 REFUND_PAYABLE(8) / 贷 REFUND_WALLET(9)       退款出金（refund CONFIRMED）
//	（平台账户沿用"只记分录不动余额"口径；REFUND_PAYABLE 余额=未退完的付款人负债，
//	  REFUND_WALLET 余额恒 0——注资不入账，出金分录负余额风险由对账豁免口径说明）
//
// 幂等：entry_no 单字段唯一（PAYIN:{pay_id} / FEE:{pay_id} / SWEEP:{batch}:{addrID} /
// GAS:{batch} / REFUNDIN:{tx_hash} / REFUNDOUT:{pay_id}），重复消费被唯一索引拦截。
// 金额大数运算（18 位 wei 定点），手续费向零取整。
package ledger

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/wallet_svr/internal/config"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 平台账户固定 ID 语义（ledger_account_tab.account_type）

// ConfirmedPayload chain_svr scan.ConfirmedPayload 同 schema
type ConfirmedPayload struct {
	PayID       string `json:"pay_id"`
	TxHash      string `json:"tx_hash"`
	Amount      string `json:"amount"`
	ChainID     int64  `json:"chain_id"`
	Token       string `json:"token"`
	Late        bool   `json:"late"`
	Overpaid    bool   `json:"overpaid"`
	ConfirmedAt string `json:"confirmed_at"`
}

// SweepBatchPayload chain_svr sweep.SweepBatchPayload 同 schema
type SweepBatchPayload struct {
	BatchID string           `json:"batch_id"`
	ChainID int64            `json:"chain_id"`
	Token   string           `json:"token"`
	To      string           `json:"to"`
	TxHash  string           `json:"tx_hash"`
	GasCost string           `json:"gas_cost"`
	Mode    string           `json:"mode"`
	Items   []SweepBatchItem `json:"items"`
}

type SweepBatchItem struct {
	AddressID int64  `json:"address_id"`
	Addr      string `json:"addr"`
	PayID     string `json:"pay_id"`
	Amount    string `json:"amount"`
}

type Ledger struct {
	cfg    config.Config
	q      *query.Query
	db     *gorm.DB
	broker *mq.Broker
	repo   *repo.Repos
}

func New(cfg config.Config, q *query.Query, db *gorm.DB, broker *mq.Broker, repos *repo.Repos) *Ledger {
	return &Ledger{cfg: cfg, q: q, db: db, broker: broker, repo: repos}
}

// Start 订阅两路事件（at-least-once：处理成功才 commit；entry_no 幂等兜底）。
// 先 EnsureTopics：消费主题不存在时 kafka-go consumer group 空转不 Join，
// 后续消息（含 auto-create 主题）永久收不到——服务各自保证消费主题先建（td_v3 §4.3）。
func (l *Ledger) Start(ctx context.Context) error {
	if err := l.broker.EnsureTopics(mq.TopicPaymentConfirmed, mq.TopicName("sweep.batch.confirmed")); err != nil {
		return fmt.Errorf("ensure topics: %w", err)
	}
	go func() {
		if err := l.broker.Subscribe(ctx, mq.TopicPaymentConfirmed, "wallet_svr",
			func(ctx context.Context, evt mq.Event) error {
				var pl ConfirmedPayload
				if err := evt.DecodePayload(&pl); err != nil {
					logx.Errorf("[ledger] decode: %v（毒消息跳过）", err)
					return nil
				}
				return l.onPaymentConfirmed(ctx, pl)
			}); err != nil {
			logx.Errorf("[ledger] subscribe payment.confirmed exit: %v", err)
		}
	}()
	go func() {
		if err := l.broker.Subscribe(ctx, mq.TopicName("sweep.batch.confirmed"), "wallet_svr-addr",
			func(ctx context.Context, evt mq.Event) error {
				var pl SweepBatchPayload
				if err := evt.DecodePayload(&pl); err != nil {
					logx.Errorf("[ledger] decode sweep: %v（毒消息跳过）", err)
					return nil
				}
				return l.onSweepConfirmed(ctx, pl)
			}); err != nil {
			logx.Errorf("[ledger] subscribe sweep.batch.confirmed exit: %v", err)
		}
	}()
	return nil
}

// onPaymentConfirmed 记账：PAY_IN + FEE_DEDUCT（同一事务）
func (l *Ledger) onPaymentConfirmed(ctx context.Context, pl ConfirmedPayload) error {
	q := l.q
	pay, err := q.PaymentsTab.WithContext(ctx).
		Where(q.PaymentsTab.PayID.Eq(pl.PayID)).First()
	if err != nil {
		return fmt.Errorf("load payment %s: %w", pl.PayID, err)
	}
	paid, err := chain.Decimal18ToWei(pl.Amount)
	if err != nil {
		return fmt.Errorf("parse paid %q: %w", pl.Amount, err)
	}
	// 费率在商家档案（merchant_tab.fee_rate），快照入 memo 审计
	merchant, err := q.MerchantTab.WithContext(ctx).
		Where(q.MerchantTab.ID.Eq(pay.MerchantID)).First()
	if err != nil {
		return fmt.Errorf("load merchant %d: %w", pay.MerchantID, err)
	}
	fee := calcFee(paid, merchant.FeeRate)
	feeRateSnapshot := merchant.FeeRate
	currency := currencyOf(pl.Token)

	// 幂等预检：分录已存在 = 重复投递，整单跳过（返回 nil 让消费组 commit，
	// 否则靠唯一键报错会把同一消息打成无限重投循环）
	exists, err := l.entryExists(ctx, l.db, consts.EntryNoPayIn+pl.PayID)
	if err != nil {
		return err
	}
	if exists {
		logx.Infof("[ledger] pay=%s 分录已存在（重复投递幂等跳过）", pl.PayID)
		return nil
	}

	err = l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// PAY_IN：借 在途 / 贷 商户 pending
		transit, err := l.account(ctx, tx, 0, consts.AcctDepositTransit, currency)
		if err != nil {
			return err
		}
		merchant, err := l.account(ctx, tx, pay.MerchantID, consts.AcctMerchant, currency)
		if err != nil {
			return err
		}
		if err := l.entry(ctx, tx, consts.EntryNoPayIn+pl.PayID, transit, consts.DirectionDebit, paid, consts.EntryPayIn,
			"PAYMENT", pl.PayID, fmt.Sprintf("tx=%s", pl.TxHash)); err != nil {
			return err
		}
		if err := l.credit(ctx, tx, merchant, paid); err != nil {
			return err
		}
		if err := l.entry(ctx, tx, consts.EntryNoPayIn+pl.PayID, merchant, consts.DirectionCredit, paid, consts.EntryPayIn,
			"PAYMENT", pl.PayID, fmt.Sprintf("overpaid=%v", pl.Overpaid)); err != nil {
			return err
		}
		if fee.Sign() == 0 {
			return nil
		}
		// FEE_DEDUCT：借 商户 pending / 贷 手续费收入
		feeAcct, err := l.account(ctx, tx, 0, consts.AcctFeeIncome, currency)
		if err != nil {
			return err
		}
		if err := l.debit(ctx, tx, merchant, fee); err != nil {
			return err
		}
		if err := l.entry(ctx, tx, consts.EntryNoFee+pl.PayID, merchant, consts.DirectionDebit, fee, consts.EntryFeeDeduct,
			"PAYMENT", pl.PayID, fmt.Sprintf("fee_rate=%s", feeRateSnapshot)); err != nil {
			return err
		}
		if err := l.credit(ctx, tx, feeAcct, fee); err != nil {
			return err
		}
		return l.entry(ctx, tx, consts.EntryNoFee+pl.PayID, feeAcct, consts.DirectionCredit, fee, consts.EntryFeeDeduct,
			"PAYMENT", pl.PayID, "fee income")
	})
	if err != nil {
		return err
	}
	logx.Infof("[ledger] pay=%s 记账完成 paid=%s fee=%s", pl.PayID, pl.Amount, chain.WeiToDecimal18(fee))
	return nil
}

// sweepEntryNo SWEEP 分录号：batch + payID（同地址多笔付款各自成账）
func sweepEntryNo(batchID string, it SweepBatchItem) string {
	return fmt.Sprintf("SWEEP:%s:%s", batchID, it.PayID)
}

// onSweepConfirmed 地址 SWEEPED + SWEEP_OUT/GAS_COST 记账
func (l *Ledger) onSweepConfirmed(ctx context.Context, pl SweepBatchPayload) error {
	q := l.q
	// 先记账（账先行），成功后再推地址状态
	err := l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		currency := currencyOf(pl.Token)
		// 幂等预检：首条 SWEEP 分录已存在 = 重复投递，整批跳过（地址推进另有 CAS 守护）
		if len(pl.Items) > 0 {
			first := sweepEntryNo(pl.BatchID, pl.Items[0])
			exists, dErr := l.entryExists(ctx, tx, first)
			if dErr != nil {
				return dErr
			}
			if exists {
				logx.Infof("[ledger] sweep batch=%s 分录已存在（重复投递幂等跳过）", pl.BatchID)
				return nil
			}
		}
		transit, err := l.account(ctx, tx, 0, consts.AcctDepositTransit, currency)
		if err != nil {
			return err
		}
		aggregate, err := l.account(ctx, tx, 0, consts.AcctAggregate, currency)
		if err != nil {
			return err
		}
		total := new(big.Int)
		for _, it := range pl.Items {
			amt, dErr := chain.Decimal18ToWei(it.Amount)
			if dErr != nil {
				return dErr
			}
			total = new(big.Int).Add(total, amt)
			// entry_no 按 payID 粒度：同地址多笔付款（复用地址）在同一批次会产生
			// 多个 item，按 addressID 会自撞唯一键并回滚整批（2026-12-22 集成实测踩坑）
			entryNo := sweepEntryNo(pl.BatchID, it)
			if err := l.entry(ctx, tx, entryNo, aggregate, consts.DirectionDebit, amt, consts.EntrySweepOut,
				"SWEEP", pl.BatchID, fmt.Sprintf("addr=%s pay=%s", it.Addr, it.PayID)); err != nil {
				return err
			}
			if err := l.entry(ctx, tx, entryNo, transit, consts.DirectionCredit, amt, consts.EntrySweepOut,
				"SWEEP", pl.BatchID, fmt.Sprintf("addr=%s", it.Addr)); err != nil {
				return err
			}
		}
		// GAS_COST：借 费用-Gas / 贷 Gas Station（平台承担，不扣商户）
		gas, dErr := chain.Decimal18ToWei(pl.GasCost)
		if dErr != nil {
			return dErr
		}
		if gas.Sign() > 0 {
			expense, err := l.account(ctx, tx, 0, consts.AcctExpenseGas, currency)
			if err != nil {
				return err
			}
			gasStation, err := l.account(ctx, tx, 0, consts.AcctGasStation, consts.CurrencyNative)
			if err != nil {
				return err
			}
			if err := l.entry(ctx, tx, consts.EntryNoGas+pl.BatchID, expense, consts.DirectionDebit, gas, consts.EntryGasCost,
				"SWEEP", pl.BatchID, fmt.Sprintf("tx=%s", pl.TxHash)); err != nil {
				return err
			}
			if err := l.entry(ctx, tx, consts.EntryNoGas+pl.BatchID, gasStation, consts.DirectionCredit, gas, consts.EntryGasCost,
				"SWEEP", pl.BatchID, "gas station out"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// 幂等冲突（重放）视为已记账：仍推进地址
		logx.Infof("[ledger] sweep batch %s 记账: %v", pl.BatchID, err)
	}
	// 地址状态推进（wallet_svr 是地址状态唯一写者）：BOUND/SWEEPING → SWEEPED + 冷却起点
	now := nowPtr()
	for _, it := range pl.Items {
		_, _ = q.AddressPoolTab.WithContext(ctx).
			Where(q.AddressPoolTab.ID.Eq(it.AddressID),
				q.AddressPoolTab.Status.In(2, 3)).
			Updates(model.AddressPoolTab{Status: consts.AddrSweeped, ReuseReadyAt: now})
	}
	logx.Infof("[ledger] sweep batch=%s 分录完成 + 地址推进 SWEEPED", pl.BatchID)
	return nil
}

// ---- 退款记账轮（晚付异常退款，td_v3 §10.1；2026-12-27 补齐 ledger 缺口）----

// RefundBookingRound 退款双段记账（cron 周期调用，幂等可重入）：
//
//	REFUND_IN：tx_receipt MISMATCH(ORDER_CLOSED) 且未记账的晚付到账 →
//	           借 DEPOSIT_TRANSIT / 贷 REFUND_PAYABLE（对付款人负债）；
//	           记账完成回写 receipt.processed=1（该状态行此标志本就未用，作记账书签防重复扫描）
//	REFUND_OUT：refund_tab CONFIRMED（扫链已确认上链）且未记账 →
//	           借 REFUND_PAYABLE / 贷 REFUND_WALLET（出金钱包资产）；
//	           pay_id 唯一 ⇒ REFUNDOUT:{pay_id} 天然一单一账
//
// 多笔晚付只退一笔的场景：REFUND_PAYABLE 留存差额 = 仍未退付的负债（语义自洽）。
func (l *Ledger) RefundBookingRound(ctx context.Context) error {
	inN, err := l.bookRefundIns(ctx)
	if err != nil {
		return fmt.Errorf("refund_in: %w", err)
	}
	outN, err := l.bookRefundOuts(ctx)
	if err != nil {
		return fmt.Errorf("refund_out: %w", err)
	}
	if inN+outN > 0 {
		logx.Infof("[ledger] 退款记账 REFUND_IN=%d REFUND_OUT=%d", inN, outN)
	}
	return nil
}

// bookRefundIns 晚付到账入账（ORDER_CLOSED 回执 → REFUND_IN）
func (l *Ledger) bookRefundIns(ctx context.Context) (int, error) {
	q := l.q
	var rows []model.TxReceiptTab
	err := q.TxReceiptTab.WithContext(ctx).
		Where(q.TxReceiptTab.Status.Eq(consts.ReceiptMismatch),
			q.TxReceiptTab.MismatchReason.Eq(consts.MismatchOrderClosed),
			q.TxReceiptTab.BoundPayID.Neq(""),
			q.TxReceiptTab.Processed.Eq(0)).
		Order(q.TxReceiptTab.ID).Limit(200).
		Scan(&rows)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		entryNo := consts.EntryNoRefundIn + r.TxHash
		amt, pErr := chain.Decimal18ToWei(r.Amount)
		if pErr != nil {
			return n, fmt.Errorf("receipt %s amount %q: %w", r.TxHash, r.Amount, pErr)
		}
		err = l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if exists, dErr := l.entryExists(ctx, tx, entryNo); dErr != nil || exists {
				return dErr // 已记账（幂等跳过）
			}
			transit, aErr := l.account(ctx, tx, 0, consts.AcctDepositTransit, currencyOf(r.TokenAddr))
			if aErr != nil {
				return aErr
			}
			payable, aErr := l.account(ctx, tx, 0, consts.AcctRefundPayable, currencyOf(r.TokenAddr))
			if aErr != nil {
				return aErr
			}
			if err := l.entry(ctx, tx, entryNo, transit, consts.DirectionDebit, amt, consts.EntryRefundIn,
				"PAYMENT", r.BoundPayID, fmt.Sprintf("tx=%s from=%s 晚付到账待退款", r.TxHash, r.FromAddr)); err != nil {
				return err
			}
			return l.entry(ctx, tx, entryNo, payable, consts.DirectionCredit, amt, consts.EntryRefundIn,
				"PAYMENT", r.BoundPayID, fmt.Sprintf("pay=%s 付款人负债", r.BoundPayID))
		})
		if err != nil {
			return n, err
		}
		if _, err := q.TxReceiptTab.WithContext(ctx).
			Where(q.TxReceiptTab.TxHash.Eq(r.TxHash)).
			Updates(model.TxReceiptTab{Processed: 1}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// bookRefundOuts 退款出金出账（refund CONFIRMED → REFUND_OUT）
func (l *Ledger) bookRefundOuts(ctx context.Context) (int, error) {
	q := l.q
	var rows []model.RefundTab
	err := q.RefundTab.WithContext(ctx).
		Where(q.RefundTab.Status.Eq(consts.RefundConfirmed)).
		Order(q.RefundTab.ID).Limit(200).
		Scan(&rows)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rows {
		entryNo := consts.EntryNoRefundOut + r.PayID
		amt, pErr := chain.Decimal18ToWei(r.Amount)
		if pErr != nil {
			return n, fmt.Errorf("refund %s amount %q: %w", r.RefundNo, r.Amount, pErr)
		}
		err = l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if exists, dErr := l.entryExists(ctx, tx, entryNo); dErr != nil || exists {
				return dErr // 已记账（幂等跳过）
			}
			payable, aErr := l.account(ctx, tx, 0, consts.AcctRefundPayable, currencyOf(r.TokenAddr))
			if aErr != nil {
				return aErr
			}
			walletAcct, aErr := l.account(ctx, tx, 0, consts.AcctRefundWallet, currencyOf(r.TokenAddr))
			if aErr != nil {
				return aErr
			}
			if err := l.entry(ctx, tx, entryNo, payable, consts.DirectionDebit, amt, consts.EntryRefundOut,
				"REFUND", r.RefundNo, fmt.Sprintf("pay=%s 冲销付款人负债", r.PayID)); err != nil {
				return err
			}
			return l.entry(ctx, tx, entryNo, walletAcct, consts.DirectionCredit, amt, consts.EntryRefundOut,
				"REFUND", r.RefundNo, fmt.Sprintf("to=%s tx=%s wallet:refund 出金（注资不入账）", r.PayerAddr, r.RefundTxHash))
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ---- 账户与分录基础操作 ----

// account get-or-create（事务内 FOR UPDATE 锁行，防并发建户/并发余额更新）
func (l *Ledger) account(ctx context.Context, tx *gorm.DB, merchantID int64, acctType int16, currency string) (*model.LedgerAccountTab, error) {
	var acct model.LedgerAccountTab
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("merchant_id = ? AND account_type = ? AND currency = ?", merchantID, acctType, currency).
		First(&acct).Error
	if err == nil {
		return &acct, nil
	}
	newAcct := model.LedgerAccountTab{
		MerchantID: merchantID, AccountType: acctType, Currency: currency,
		PendingBalance: "0", AvailableBalance: "0", SettledBalance: "0",
	}
	if err := tx.WithContext(ctx).Create(&newAcct).Error; err != nil {
		// 并发建户冲突 → 重查
		if e2 := tx.WithContext(ctx).
			Where("merchant_id = ? AND account_type = ? AND currency = ?", merchantID, acctType, currency).
			First(&acct).Error; e2 == nil {
			return &acct, nil
		}
		return nil, fmt.Errorf("create account %d/%d/%s: %w", merchantID, acctType, currency, err)
	}
	acct = newAcct
	return &acct, nil
}

// credit 贷记（负债/权益类增加 → pending +）
func (l *Ledger) credit(ctx context.Context, tx *gorm.DB, acct *model.LedgerAccountTab, amount *big.Int) error {
	return l.shift(ctx, tx, acct, amount, +1)
}

// debit 借记（pending -；向零取整下限保护由业务层保证不透支）
func (l *Ledger) debit(ctx context.Context, tx *gorm.DB, acct *model.LedgerAccountTab, amount *big.Int) error {
	return l.shift(ctx, tx, acct, amount, -1)
}

func (l *Ledger) shift(ctx context.Context, tx *gorm.DB, acct *model.LedgerAccountTab, amount *big.Int, sign int) error {
	bal, err := chain.Decimal18ToWei(acct.PendingBalance)
	if err != nil {
		return fmt.Errorf("parse balance %q: %w", acct.PendingBalance, err)
	}
	if sign > 0 {
		bal = new(big.Int).Add(bal, amount)
	} else {
		bal = new(big.Int).Sub(bal, amount)
	}
	newStr := chain.WeiToDecimal18(bal)
	if err := tx.WithContext(ctx).Model(&model.LedgerAccountTab{}).
		Where("id = ?", acct.ID).
		Update("pending_balance", newStr).Error; err != nil {
		return err
	}
	acct.PendingBalance = newStr
	return nil
}

// entryExists 幂等预检：entry_no 是否已落库（重复投递跳过用，防唯一键报错引发无限重投）
func (l *Ledger) entryExists(ctx context.Context, tx *gorm.DB, entryNo string) (bool, error) {
	var n int64
	if err := tx.WithContext(ctx).
		Model(&model.LedgerEntryTab{}).
		Where("entry_no = ?", entryNo).
		Limit(1).
		Count(&n).Error; err != nil {
		return false, fmt.Errorf("entry exists %s: %w", entryNo, err)
	}
	return n > 0, nil
}

// entry 写分录（entry_no 唯一幂等；方向：1=DEBIT 2=CREDIT）
func (l *Ledger) entry(ctx context.Context, tx *gorm.DB, entryNo string, acct *model.LedgerAccountTab,
	direction int16, amount *big.Int, entryType, refType, refID, memo string) error {
	if err := tx.WithContext(ctx).Create(&model.LedgerEntryTab{
		EntryNo: entryNo, AccountID: acct.ID, MerchantID: acct.MerchantID,
		Direction: direction, Amount: chain.WeiToDecimal18(amount),
		BalanceAfter: acct.PendingBalance, EntryType: entryType,
		RefType: refType, RefID: refID, Memo: memo,
		OccurredAt: time.Now(), // TIMESTAMPTZ 显式赋值
	}).Error; err != nil {
		return fmt.Errorf("entry %s: %w", entryNo, err)
	}
	return nil
}

// calcFee fee = floor(paid × feeRate)；feeRate 为人类可读小数（"0.005"）
func calcFee(paid *big.Int, feeRate string) *big.Int {
	rate, ok := new(big.Rat).SetString(feeRate)
	if !ok || rate.Sign() <= 0 {
		return big.NewInt(0)
	}
	fee := new(big.Rat).Mul(new(big.Rat).SetInt(paid), rate)
	// floor（向零取整：商户不吃精度亏，平台不占小数便宜）
	return new(big.Int).Quo(fee.Num(), fee.Denom())
}

// currencyOf token 合约地址 → 账本币种键（本地演示直接用合约地址作 currency；
// 生产映射 TokenA/TokenB 代称）
func currencyOf(tokenAddr string) string {
	return tokenAddr
}

func nowPtr() *time.Time {
	t := time.Now()
	return &t
}

// ---- 结算批次生成（td_v3 §4.8：定时把商户 Pending 流转 Available 并生成批次）----

// SettlementBatchPayload settlement.batch 事件负载（settle_svr 消费打款）
type SettlementBatchPayload struct {
	BatchNo    string `json:"batch_no"`
	MerchantID int64  `json:"merchant_id"`
	Currency   string `json:"currency"` // token 合约地址口径（与 ledger currency 一致）
	Total      string `json:"total"`    // Σ paid
	Fee        string `json:"fee"`      // Σ fee
	Net        string `json:"net"`      // 打款额
	PayoutAddr string `json:"payout_addr"`
}

// GenerateSettlementBatches 每轮：商户 pending>0 → 全额流转 Available → 建 GENERATED 批次 → 发事件
// 前置冻结检查（td_v3 §4.9）：当日对账不平账（reconcile_result_tab 最新判定）→ 跳过本轮生成
// （演示口径：total = pending 余额 + 该商户 FEE_DEDUCT 汇总；net = pending）
func (l *Ledger) GenerateSettlementBatches(ctx context.Context) error {
	frozen, err := l.repo.Reconcile.UnbalancedToday(ctx, time.Now())
	if err != nil {
		return fmt.Errorf("冻结检查: %w", err)
	}
	if frozen {
		logx.Errorf("[ledger] 当日对账不平账 → 冻结新结算批次生成（待运营介入恢复平衡）")
		return nil
	}

	rows, err := l.repo.Ledger.MerchantPendingRows(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		// 手续费汇总（该商户全部 FEE_DEDUCT 借条目；repo 收口）
		feeSum, feeErr := l.repo.Ledger.SumMerchantFee(ctx, r.MerchantID, r.Currency)
		if feeErr != nil {
			return feeErr
		}

		pendingWei, dErr := chain.Decimal18ToWei(r.Pending)
		if dErr != nil || pendingWei.Sign() <= 0 {
			continue
		}
		feeWei, _ := chain.Decimal18ToWei(feeSum)
		totalWei := new(big.Int).Add(pendingWei, feeWei)

		batchNo := fmt.Sprintf("sb-%d-%d-%s", r.MerchantID, time.Now().Unix(), randSuffix())
		payout, err := l.payoutAddrOf(ctx, r.MerchantID)
		if err != nil {
			logx.Errorf("[ledger] payout addr merchant=%d: %v", r.MerchantID, err)
			continue
		}

		txErr := l.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			// Pending → Available（全部流转，层间单向）
			if err := tx.Exec(`UPDATE ledger_account_tab
				SET pending_balance = pending_balance - ?, available_balance = available_balance + ?, updated_at = now()
				WHERE merchant_id = ? AND account_type = 1 AND currency = ?`,
				r.Pending, r.Pending, r.MerchantID, r.Currency).Error; err != nil {
				return err
			}
			return tx.Create(&model.SettlementBatchTab{
				BatchNo: batchNo, MerchantID: r.MerchantID,
				TokenAddr: r.Currency, TotalAmount: chain.WeiToDecimal18(totalWei),
				FeeAmount: chain.WeiToDecimal18(feeWei), GasCost: "0",
				NetAmount: r.Pending, Status: "GENERATED",
			}).Error
		})
		if txErr != nil {
			logx.Errorf("[ledger] batch %s: %v", batchNo, txErr)
			continue
		}
		if evt, err := mq.NewEvent(consts.EventSettlementBatch, batchNo, SettlementBatchPayload{
			BatchNo: batchNo, MerchantID: r.MerchantID, Currency: r.Currency,
			Total: chain.WeiToDecimal18(totalWei), Fee: chain.WeiToDecimal18(feeWei),
			Net: r.Pending, PayoutAddr: payout,
		}); err == nil && l.broker != nil { // broker 可空（单测环境），生产路径必注入
			if err := l.broker.Publish(ctx, mq.TopicName("settlement.batch"), evt); err != nil {
				logx.Errorf("[ledger] publish settlement.batch %s: %v（settle 轮询兜底）", batchNo, err)
			}
		}
		logx.Infof("[ledger] settlement batch=%s merchant=%d net=%s fee=%s → GENERATED",
			batchNo, r.MerchantID, r.Pending, chain.WeiToDecimal18(feeWei))
	}
	return nil
}

func (l *Ledger) payoutAddrOf(ctx context.Context, merchantID int64) (string, error) {
	var m model.MerchantTab
	if err := l.db.WithContext(ctx).
		Where("id = ?", merchantID).First(&m).Error; err != nil {
		return "", err
	}
	return m.PayoutAddr, nil
}

var randSeedCounter int64

func randSuffix() string {
	randSeedCounter++
	return fmt.Sprintf("%06d", randSeedCounter%1000000)
}
