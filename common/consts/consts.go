// Package consts 全局常量（td_v3 命名约定）：状态机、账户/分录类型、key_ref、事件、Redis key。
// 禁止在业务代码里散落字符串/数字魔法值，统一引用本包。
package consts

import "fmt"

// ---- 支付单状态（payments_tab.status，td_v3 §8.1）----
const (
	PayStatusCreated        = "CREATED"
	PayStatusWaitingPayment = "WAITING_PAYMENT"
	PayStatusConfirmed      = "CONFIRMED"
	PayStatusExpired        = "EXPIRED"
	PayStatusClosed         = "CLOSED"
	PayStatusCanceled       = "CANCELED"
)

// ---- 地址池状态（address_pool_tab.status，td_v3 §8.5）----
const (
	AddrSeeding  int16 = 0
	AddrFree     int16 = 1
	AddrBound    int16 = 2
	AddrSweeping int16 = 3
	AddrSweeped  int16 = 4
)

// ---- 归集任务状态（sweep_task_tab.status，td_v3 §8.2）----
const (
	TaskPending   = "PENDING"
	TaskFueling   = "FUELING"
	TaskApproving = "APPROVING"
	TaskSweeping  = "SWEEPING"
	TaskConfirmed = "CONFIRMED"
	TaskFailed    = "FAILED"
	TaskCanceled  = "CANCELED"
)

// 归集方式（sweep_task_tab.mode）
const (
	SweepModeDirect   int16 = 1 // 单地址直转（deposit 私钥，免 approve）
	SweepModeContract int16 = 2 // 合约批量（operator 调 BatchSweep）
)

// ---- 归集链上交易状态（sweep_tx_tab.status）----
const (
	SweepTxPending   = "PENDING"
	SweepTxSubmitted = "SUBMITTED"
	SweepTxConfirmed = "CONFIRMED"
	SweepTxFailed    = "FAILED"
)

// ---- 回调记录状态（callback_log_tab.status，td_v3 §8.4）----
const (
	CallbackPending    = "PENDING"
	CallbackDelivering = "DELIVERING"
	CallbackSuccess    = "SUCCESS"
	CallbackFailed     = "FAILED"
	CallbackDead       = "DEAD"
)

// ---- 链上回执状态与异常分级（tx_receipt_tab）----
const (
	ReceiptConfirmed = "CONFIRMED"
	ReceiptMismatch  = "MISMATCH"
)

const (
	ReviewLogOnly int16 = 0 // 仅记录备案（已释放地址）
	ReviewPending int16 = 1 // 待处理（人工审核/可能退款）
)

// 异常原因（tx_receipt_tab.mismatch_reason）
const (
	MismatchAddrReleased = "ADDR_RELEASED"
	MismatchAmountUnder  = "AMOUNT_UNDER"
	MismatchDoublePay    = "DOUBLE_PAY"
	MismatchOrderClosed  = "ORDER_CLOSED"
)

// ---- 结算批次状态（settlement_batch_tab.status，td_v3 §8.3）----
const (
	BatchGenerated = "GENERATED"
	BatchPaid      = "PAID"
	BatchConfirmed = "CONFIRMED"
	BatchFailed    = "FAILED"
	BatchCanceled  = "CANCELED"
)

// ---- 打款任务状态（payout_task_tab.status）----
const (
	PayoutPending   = "PENDING"
	PayoutSigning   = "SIGNING"
	PayoutSending   = "SENDING"
	PayoutConfirmed = "CONFIRMED"
	PayoutFailed    = "FAILED"
)

// ---- 入库任务状态（vault_task_tab.status）----
const (
	VaultPending   = "PENDING"
	VaultConfirmed = "CONFIRMED"
	VaultFailed    = "FAILED"
)

// ---- 账本（ledger_account_tab / ledger_entry_tab，td_v3 §4.8）----
// 账户类型
const (
	AcctMerchant       int16 = 1 // MERCHANT
	AcctTreasury       int16 = 2 // TREASURY（冷钱包）
	AcctFeeIncome      int16 = 3 // FEE_INCOME
	AcctExpenseGas     int16 = 4 // EXPENSE_GAS
	AcctAggregate      int16 = 5 // AGGREGATE（归集钱包）
	AcctDepositTransit int16 = 6 // DEPOSIT_TRANSIT（收款地址在途，平台级）
	AcctGasStation     int16 = 7 // GAS_STATION（手续费钱包，按 currency=native）
)

// 分录方向
const (
	DirectionDebit  int16 = 1 // 借
	DirectionCredit int16 = 2 // 贷
)

// 分录类型（entry_type；entry_no 前缀与之对应）
const (
	EntryPayIn     = "PAY_IN"
	EntryFeeDeduct = "FEE_DEDUCT"
	EntryGasCost   = "GAS_COST"
	EntrySweepOut  = "SWEEP_OUT" // 热→归集钱包
	EntryVaultIn   = "VAULT_IN"  // 归集钱包→冷钱包
	EntrySettleOut = "SETTLE_OUT"
)

// entry_no 幂等前缀（td_v3 §5.13）
const (
	EntryNoPayIn  = "PAYIN:"  // PAYIN:{pay_id}（借/贷两腿同号，uk=(entry_no,direction)）
	EntryNoFee    = "FEE:"    // FEE:{pay_id}
	EntryNoSweep  = "SWEEP:"  // SWEEP:{batch_id}:{address_id}
	EntryNoGas    = "GAS:"    // GAS:{batch_id}
	EntryNoSettle = "SETTLE:" // SETTLE:{batch_no}
)

// 原生币币种标识（ledger GAS_STATION 账户 currency）
const CurrencyNative = "NATIVE"

// ---- sign_svr key_ref（td_v3 §6.3）----
const (
	KeyRefChildPrefix = "child:" // child:{parent_addr}/{derive_index}

	WalletRefSweep    = "sweep"    // 归集钱包
	WalletRefFee      = "fee"      // 手续费钱包（operator 默认兼任）
	WalletRefOperator = "operator" // 独立合约操作者（可选）
	WalletRefCold     = "cold"     // 冷钱包
)

// 平台钱包 key_ref 全集（wallet:{ref}）
var WalletRefs = []string{WalletRefSweep, WalletRefFee, WalletRefOperator, WalletRefCold}

// ---- 事件类型（mq 信封 event_type）----
const (
	EventPaymentConfirmed    = "payment.confirmed"
	EventWalletAddrCreated   = "wallet.address.created"
	EventSweepBatchConfirmed = "sweep.batch.confirmed"
	EventSettlementBatch     = "settlement.batch"
)

// ---- Redis key（td_v3 §4.3，cpay: 前缀）----
const (
	RedisPrefix = "cpay:"
	RedisNonce  = "cpay:nonce:%d:%s" // 防重放：{merchant_id}:{nonce}
	RedisDelay  = "cpay:delay:"      // + topic
)

// NonceKey 防重放键
func NonceKey(merchantID int64, nonce string) string {
	return fmt.Sprintf(RedisNonce, merchantID, nonce)
}
