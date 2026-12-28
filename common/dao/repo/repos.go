// Package repo DAO 封装层：基于 gorm gen 的表操作统一入口。
// logic/cron 禁止直接书写原生 SQL 与裸 CAS 更新，一律调用本包方法；
// 复杂聚合/批量更新在此以 gen + 原生 SQL 混合实现并集中维护。
package repo

import (
	"context"
	"errors"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repos 全部表仓储的聚合入口（di 构造一次，注入 svc/logic）
type Repos struct {
	Payment    *PaymentRepo
	Address    *AddressRepo
	Parent     *ParentRepo
	Receipt    *ReceiptRepo
	Refund     *RefundRepo
	SweepTask  *SweepTaskRepo
	Sweep      *SweepTaskRepo // 归集聚合查询别名
	SweepTx    *SweepTxRepo
	Vault      *VaultRepo
	Payout     *PayoutRepo
	Batch      *SettlementRepo
	Ledger     *LedgerRepo
	Token      *TokenRepo
	Checkpoint *CheckpointRepo
	Reconcile  *ReconcileRepo
}

func New(db *gorm.DB, q *query.Query) *Repos {
	return &Repos{
		Payment:    &PaymentRepo{db: db, q: q},
		Address:    &AddressRepo{db: db, q: q},
		Parent:     &ParentRepo{db: db, q: q},
		Receipt:    &ReceiptRepo{db: db, q: q},
		Refund:     &RefundRepo{db: db, q: q},
		SweepTask:  &SweepTaskRepo{db: db, q: q},
		Sweep:      &SweepTaskRepo{db: db, q: q},
		SweepTx:    &SweepTxRepo{db: db, q: q},
		Vault:      &VaultRepo{db: db, q: q},
		Payout:     &PayoutRepo{db: db, q: q},
		Batch:      &SettlementRepo{db: db, q: q},
		Ledger:     &LedgerRepo{db: db, q: q},
		Token:      &TokenRepo{db: db, q: q},
		Checkpoint: &CheckpointRepo{db: db, q: q},
		Reconcile:  &ReconcileRepo{db: db, q: q},
	}
}

// ---- PaymentRepo 支付单 ----

type PaymentRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *PaymentRepo) GetByPayID(ctx context.Context, payID string) (*model.PaymentsTab, error) {
	return r.q.PaymentsTab.WithContext(ctx).Where(r.q.PaymentsTab.PayID.Eq(payID)).First()
}

func (r *PaymentRepo) GetByIdemKey(ctx context.Context, idemKey string) (*model.PaymentsTab, error) {
	return r.q.PaymentsTab.WithContext(ctx).Where(r.q.PaymentsTab.IdemKey.Eq(idemKey)).First()
}

func (r *PaymentRepo) Create(ctx context.Context, row *model.PaymentsTab) error {
	return r.q.PaymentsTab.WithContext(ctx).Create(row)
}

// Confirm CAS：WAITING_PAYMENT → CONFIRMED（含实付金额/tx_hash/确认数），返回是否命中
func (r *PaymentRepo) Confirm(ctx context.Context, payID, txHash, paidAmount string, confirmations int32) (bool, error) {
	now := time.Now()
	res, err := r.q.PaymentsTab.WithContext(ctx).
		Where(r.q.PaymentsTab.PayID.Eq(payID), r.q.PaymentsTab.Status.Eq(consts.PayStatusWaitingPayment)).
		Updates(model.PaymentsTab{Status: consts.PayStatusConfirmed,
			TxHash: &txHash, PaidAmount: paidAmount,
			Confirmations: confirmations, ConfirmedAt: &now})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// Revive CAS：EXPIRED → CONFIRMED（扫链缓冲期复活，late_flag=1）
func (r *PaymentRepo) Revive(ctx context.Context, payID, txHash, paidAmount string) (bool, error) {
	now := time.Now()
	res, err := r.q.PaymentsTab.WithContext(ctx).
		Where(r.q.PaymentsTab.PayID.Eq(payID), r.q.PaymentsTab.Status.Eq(consts.PayStatusExpired)).
		Updates(model.PaymentsTab{Status: consts.PayStatusConfirmed, LateFlag: 1,
			TxHash: &txHash, PaidAmount: paidAmount, ConfirmedAt: &now})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// MarkOverpaid 多付标记
func (r *PaymentRepo) MarkOverpaid(ctx context.Context, payID string) error {
	_, err := r.q.PaymentsTab.WithContext(ctx).
		Where(r.q.PaymentsTab.PayID.Eq(payID)).
		Updates(model.PaymentsTab{OverpaidFlag: 1})
	return err
}

// ExpireOverdue WAITING_PAYMENT 超窗 → EXPIRED（批量）。返回处理行数
func (r *PaymentRepo) ExpireOverdue(ctx context.Context) (int64, error) {
	res := r.db.WithContext(ctx).Exec(
		`UPDATE payments_tab SET status = ?, updated_at = now()
		 WHERE status = ? AND expire_at < now()`,
		consts.PayStatusExpired, consts.PayStatusWaitingPayment)
	return res.RowsAffected, res.Error
}

// CloseExpired EXPIRED 且缓冲期结束 → CLOSED（closed_at 起算地址冷却）。返回处理行数
func (r *PaymentRepo) CloseExpired(ctx context.Context, bufferMinutes int64) (int64, error) {
	res := r.db.WithContext(ctx).Exec(
		`UPDATE payments_tab SET status = ?, closed_at = now(), updated_at = now()
		 WHERE status = ? AND expire_at + make_interval(mins => ?) < now()`,
		consts.PayStatusClosed, consts.PayStatusExpired, bufferMinutes)
	return res.RowsAffected, res.Error
}

// SetClosedAddrCooldown 终态单（CLOSED/CANCELED）的绑定地址置冷却起点
// （reuse_ready_at = closed_at + cooldown；wallet_svr 释放任务到期回 FREE）。返回处理行数
func (r *PaymentRepo) SetClosedAddrCooldown(ctx context.Context, cooldownMinutes int64) (int64, error) {
	res := r.db.WithContext(ctx).Exec(
		`UPDATE address_pool_tab a SET reuse_ready_at = p.closed_at + make_interval(mins => ?), updated_at = now()
		 FROM payments_tab p
		 WHERE p.pay_id = a.bound_pay_id AND p.status IN (?, ?) AND a.status = ? AND a.reuse_ready_at IS NULL`,
		cooldownMinutes, consts.PayStatusClosed, consts.PayStatusCanceled, consts.AddrBound)
	return res.RowsAffected, res.Error
}

// ---- AddressRepo 地址池 ----

type AddressRepo struct {
	db *gorm.DB
	q  *query.Query
}

// Acquire 事务内 FOR UPDATE SKIP LOCKED 抢一条 FREE 地址并绑定（td_v3 §4.5）
func (r *AddressRepo) Acquire(ctx context.Context, chainID int64, payID string) (int64, string, error) {
	q := r.q
	var addrID int64
	var addr string
	err := q.Transaction(func(tx *query.Query) error {
		var ids []int64
		// 复用保险（td_v3 §4.5：绑定前强制余额=0 校验）：余额快照非零的 FREE 地址不绑定
		//（冷却期异常资金/释放后残留，走 tx_receipt MISMATCH 人工流程，不进新单）
		if err := tx.AddressPoolTab.WithContext(ctx).
			Where(tx.AddressPoolTab.ChainID.Eq(chainID), tx.AddressPoolTab.Status.Eq(consts.AddrFree),
				tx.AddressPoolTab.Balance.Eq("0")).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Order(tx.AddressPoolTab.ID).Limit(1).
			Pluck(tx.AddressPoolTab.ID, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			return gorm.ErrRecordNotFound
		}
		addrID = ids[0]
		// 绑定即开启新生命周期：清掉上一次占用的冷却残留。
		// 否则释放 cron 会按 stale reuse_ready_at 把带资金的复用地址误放回 FREE
		//（2026-12-22 从零集成测试实测踩坑：新付款滞留 FREE 地址，归集永远看不到）
		res, err := tx.AddressPoolTab.WithContext(ctx).
			Where(tx.AddressPoolTab.ID.Eq(addrID), tx.AddressPoolTab.Status.Eq(consts.AddrFree)).
			Updates(map[string]interface{}{
				"status": consts.AddrBound, "bound_pay_id": payID, "reuse_ready_at": nil,
			})
		if err != nil {
			return err
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		row, err := tx.AddressPoolTab.WithContext(ctx).Where(tx.AddressPoolTab.ID.Eq(addrID)).First()
		if err != nil {
			return err
		}
		addr = row.Addr
		return nil
	})
	return addrID, addr, err
}

// Release 解绑（订单取消）
func (r *AddressRepo) Release(ctx context.Context, addressID int64, payID string) (bool, error) {
	res, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(addressID),
			r.q.AddressPoolTab.BoundPayID.Eq(payID),
			r.q.AddressPoolTab.Status.Eq(consts.AddrBound)).
		Updates(model.AddressPoolTab{Status: consts.AddrFree, BoundPayID: ""})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

func (r *AddressRepo) GetByAddr(ctx context.Context, addr string) (*model.AddressPoolTab, error) {
	return r.q.AddressPoolTab.WithContext(ctx).Where(r.q.AddressPoolTab.Addr.Eq(addr)).First()
}

func (r *AddressRepo) GetByID(ctx context.Context, id int64) (*model.AddressPoolTab, error) {
	return r.q.AddressPoolTab.WithContext(ctx).Where(r.q.AddressPoolTab.ID.Eq(id)).First()
}

func (r *AddressRepo) Create(ctx context.Context, row *model.AddressPoolTab) error {
	row.Balance, row.NativeBalance = "0", "0" // numeric→string 零值空串 PG 不认
	return r.q.AddressPoolTab.WithContext(ctx).Create(row)
}

// CountFree 统计链上 FREE 可用地址数
func (r *AddressRepo) CountFree(ctx context.Context, chainID int64) (int64, error) {
	return r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ChainID.Eq(chainID), r.q.AddressPoolTab.Status.Eq(consts.AddrFree)).
		Count()
}

// SetSweeping CAS：BOUND → SWEEPING（占位防重复归集）
func (r *AddressRepo) SetSweeping(ctx context.Context, addressID int64) (bool, error) {
	res, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(addressID), r.q.AddressPoolTab.Status.Eq(consts.AddrBound)).
		Updates(model.AddressPoolTab{Status: consts.AddrSweeping})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// RollbackSweeping SWEEPING → BOUND（归集失败回滚，下轮重试）
func (r *AddressRepo) RollbackSweeping(ctx context.Context, addressID int64) error {
	_, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(addressID), r.q.AddressPoolTab.Status.Eq(consts.AddrSweeping)).
		Updates(model.AddressPoolTab{Status: consts.AddrBound})
	return err
}

// SetSweeped SWEEPING → SWEEPED + 冷却起点
func (r *AddressRepo) SetSweeped(ctx context.Context, addressID int64, reuseReadyAt time.Time) error {
	_, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(addressID), r.q.AddressPoolTab.Status.Eq(consts.AddrSweeping)).
		Updates(model.AddressPoolTab{Status: consts.AddrSweeped, ReuseReadyAt: &reuseReadyAt})
	return err
}

// ReleaseExpired SWEEPED + 冷却期满 → FREE（返回释放数量）
func (r *AddressRepo) ReleaseExpired(ctx context.Context, now time.Time) (int64, error) {
	res, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.Status.Eq(consts.AddrSweeped),
			r.q.AddressPoolTab.ReuseReadyAt.IsNotNull(),
			r.q.AddressPoolTab.ReuseReadyAt.Lte(now)).
		Updates(model.AddressPoolTab{Status: consts.AddrFree, BoundPayID: ""})
	if err != nil {
		return 0, err
	}
	return res.RowsAffected, nil
}

// ListSnapshotBatch 余额快照采样批次：按上次采样时间轮转（NULL 最先 → 新地址优先覆盖，
// 之后最久未采样的先来），全状态地址均入样（native 全量；token 快照仅对非 FREE 绑定地址）。
// td_v3 §4.5 余额快照：供归集判断/释放校验/绑定前余额=0 复用保险
func (r *AddressRepo) ListSnapshotBatch(ctx context.Context, limit int) ([]model.AddressPoolTab, error) {
	var rows []model.AddressPoolTab
	err := r.q.AddressPoolTab.WithContext(ctx).
		Order(r.q.AddressPoolTab.LastBalanceAt). // PG ASC 默认 NULLS FIRST
		Order(r.q.AddressPoolTab.ID).
		Limit(limit).
		Scan(&rows)
	return rows, err
}

// SaveNativeSnapshot 原生币余额快照（全状态地址）
func (r *AddressRepo) SaveNativeSnapshot(ctx context.Context, id int64, native string, at time.Time) error {
	_, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(id)).
		Updates(map[string]interface{}{"native_balance": native, "last_balance_at": at})
	return err
}

// SaveTokenSnapshot 代币余额快照（非 FREE 绑定地址；0 也写回，清掉异常资金释放阻拦标记）
func (r *AddressRepo) SaveTokenSnapshot(ctx context.Context, id int64, balance string, at time.Time) error {
	_, err := r.q.AddressPoolTab.WithContext(ctx).
		Where(r.q.AddressPoolTab.ID.Eq(id)).
		Updates(map[string]interface{}{"balance": balance, "last_balance_at": at})
	return err
}

// ---- ParentRepo 父地址 ----

type ParentRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *ParentRepo) Create(ctx context.Context, row *model.AddrParentTab) error {
	return r.q.AddrParentTab.WithContext(ctx).Create(row)
}

func (r *ParentRepo) GetByAddr(ctx context.Context, addr string) (*model.AddrParentTab, error) {
	return r.q.AddrParentTab.WithContext(ctx).Where(r.q.AddrParentTab.ParentAddr.Eq(addr)).First()
}

// ---- ReceiptRepo 链上回执（用户支付交易，tx_hash 单字段唯一）----

type ReceiptRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *ReceiptRepo) Create(ctx context.Context, row *model.TxReceiptTab) error {
	return r.q.TxReceiptTab.WithContext(ctx).Create(row)
}

func (r *ReceiptRepo) ExistsByTxHash(ctx context.Context, txHash string) (bool, error) {
	cnt, err := r.q.TxReceiptTab.WithContext(ctx).
		Where(r.q.TxReceiptTab.TxHash.Eq(txHash)).Count()
	return cnt > 0, err
}

func (r *ReceiptRepo) ListUnconfirmedEvents(ctx context.Context, limit int) ([]model.TxReceiptTab, error) {
	var rows []model.TxReceiptTab
	err := r.q.TxReceiptTab.WithContext(ctx).
		Where(r.q.TxReceiptTab.Processed.Eq(0),
			r.q.TxReceiptTab.Status.Eq(consts.ReceiptConfirmed),
			r.q.TxReceiptTab.BoundPayID.Neq("")).
		Order(r.q.TxReceiptTab.ID).Limit(limit).Scan(&rows)
	return rows, err
}

func (r *ReceiptRepo) MarkProcessed(ctx context.Context, txHash string) error {
	_, err := r.q.TxReceiptTab.WithContext(ctx).
		Where(r.q.TxReceiptTab.TxHash.Eq(txHash)).
		Updates(model.TxReceiptTab{Processed: 1})
	return err
}

// FindLateClosedByPayID 订单关单后扫链才发现的晚付入账（ORDER_CLOSED，review_flag=1 待处理）。
// 同地址多笔异常取最新一笔（退款按最新回执金额受理）
func (r *ReceiptRepo) FindLateClosedByPayID(ctx context.Context, payID string) (*model.TxReceiptTab, error) {
	return r.q.TxReceiptTab.WithContext(ctx).
		Where(r.q.TxReceiptTab.BoundPayID.Eq(payID),
			r.q.TxReceiptTab.MismatchReason.Eq(consts.MismatchOrderClosed)).
		Order(r.q.TxReceiptTab.ID.Desc()).
		First()
}

// ---- RefundRepo 退款申请（晚付异常订单，uk pay_id 幂等 + (merchant_id,nonce) 防重放）----

type RefundRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *RefundRepo) Create(ctx context.Context, row *model.RefundTab) error {
	return r.q.RefundTab.WithContext(ctx).Create(row)
}

func (r *RefundRepo) GetByPayID(ctx context.Context, payID string) (*model.RefundTab, error) {
	return r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.PayID.Eq(payID)).First()
}

// CreateOrGet pay_id 唯一键幂等：插入成功返回 (row, true)；冲突返回已有申请 (existing, false)。
// 非 pay_id 冲突（如 (merchant_id,nonce) 撞键=签名重放）原样返回错误由上层区分语义
func (r *RefundRepo) CreateOrGet(ctx context.Context, row *model.RefundTab) (existing *model.RefundTab, created bool, err error) {
	if err = r.q.RefundTab.WithContext(ctx).Create(row); err == nil {
		return row, true, nil
	}
	got, gErr := r.GetByPayID(ctx, row.PayID)
	if gErr != nil {
		return nil, false, err // 不是幂等冲突（nonce 撞键等），透传原始错误
	}
	return got, false, nil
}

func (r *RefundRepo) MarkStatus(ctx context.Context, payID, status, refundTxHash string) error {
	upd := model.RefundTab{Status: status}
	if refundTxHash != "" {
		upd.RefundTxHash = refundTxHash
	}
	_, err := r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.PayID.Eq(payID)).Updates(upd)
	return err
}

// ListForSend 退款执行输入：待发送（PENDING）+ 发送中断恢复（SENDING 且 tx_hash 空=签名前崩溃，
// 交易必未广播，重发安全）；已带 tx_hash 的 SENDING 不进列表（广播结果未知，禁止自动重发）
func (r *RefundRepo) ListForSend(ctx context.Context, limit int) ([]model.RefundTab, error) {
	var rows []model.RefundTab
	err := r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.Status.In(consts.RefundPending)).
		Or(r.q.RefundTab.Status.Eq(consts.RefundSending), r.q.RefundTab.RefundTxHash.Eq("")).
		Order(r.q.RefundTab.ID).Limit(limit).Scan(&rows)
	return rows, err
}

// Claim CAS：PENDING → SENDING（占位防重复发送），返回是否命中
func (r *RefundRepo) Claim(ctx context.Context, payID string) (bool, error) {
	res, err := r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.PayID.Eq(payID), r.q.RefundTab.Status.Eq(consts.RefundPending)).
		Updates(model.RefundTab{Status: consts.RefundSending})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// MarkTxIfEmpty 广播前回填退款交易哈希（tx_hash 为空才写，防并发轮覆盖已广播哈希）。
// 先落哈希后广播：崩溃窗口内扫链可按哈希确认，避免"钱已上链、状态未推进"
func (r *RefundRepo) MarkTxIfEmpty(ctx context.Context, payID, txHash string) (bool, error) {
	res, err := r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.PayID.Eq(payID), r.q.RefundTab.Status.Eq(consts.RefundSending),
			r.q.RefundTab.RefundTxHash.Eq("")).
		Updates(model.RefundTab{RefundTxHash: txHash})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// ListStaleSending SENDING 且已带哈希但长时间未确认（广播结果未知）——仅告警转人工，
// 不自动重置/重发（自动重发在"上链只是还没扫到"的场景下是双花）
func (r *RefundRepo) ListStaleSending(ctx context.Context, staleBefore time.Time) ([]model.RefundTab, error) {
	var rows []model.RefundTab
	err := r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.Status.Eq(consts.RefundSending),
			r.q.RefundTab.RefundTxHash.Neq(""),
			r.q.RefundTab.UpdatedAt.Lt(staleBefore)).
		Order(r.q.RefundTab.ID).Limit(50).Scan(&rows)
	return rows, err
}

// FindByRefundTxHash 扫链确认入口：from=退款钱包 的交易按哈希反查退款单
func (r *RefundRepo) FindByRefundTxHash(ctx context.Context, txHash string) (*model.RefundTab, error) {
	return r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.RefundTxHash.Eq(txHash)).First()
}

// FindSendingByPayee 哈希未命中时的语义兜底匹配（广播后崩溃未落哈希 / 同 nonce 替换）：
// from 固定为退款钱包的前提下，(收款人, 代币, 金额, SENDING) 唯一指向本退款单；
// 未命中返回 gorm.ErrRecordNotFound（调用方按异常出账告警处理）
func (r *RefundRepo) FindSendingByPayee(ctx context.Context, payerAddr, tokenAddr, amount string) (*model.RefundTab, error) {
	return r.q.RefundTab.WithContext(ctx).
		Where(r.q.RefundTab.Status.Eq(consts.RefundSending),
			r.q.RefundTab.PayerAddr.Eq(payerAddr),
			r.q.RefundTab.TokenAddr.Eq(tokenAddr),
			r.q.RefundTab.Amount.Eq(amount)).
		Order(r.q.RefundTab.ID).First()
}

// ---- SweepTaskRepo 归集任务 ----

type SweepTaskRepo struct {
	db *gorm.DB
	q  *query.Query
}

// CreateOrGet 创建任务；已存在时返回已有任务与 false（复用实现重试语义）
func (r *SweepTaskRepo) CreateOrGet(ctx context.Context, row *model.SweepTaskTab) (existing *model.SweepTaskTab, created bool, err error) {
	if err = r.q.SweepTaskTab.WithContext(ctx).Create(row); err == nil {
		return row, true, nil
	}
	got, gErr := r.q.SweepTaskTab.WithContext(ctx).
		Where(r.q.SweepTaskTab.TaskNo.Eq(row.TaskNo)).First()
	if gErr != nil {
		return nil, false, err
	}
	return got, false, nil
}

// SetStatus 未完成任务状态推进（细分态：PENDING→FUELING→APPROVING→SWEEPING→CONFIRMED）
func (r *SweepTaskRepo) SetStatus(ctx context.Context, taskID int64, status string) error {
	_, err := r.q.SweepTaskTab.WithContext(ctx).
		Where(r.q.SweepTaskTab.ID.Eq(taskID), r.q.SweepTaskTab.Status.Neq(consts.TaskConfirmed)).
		Updates(model.SweepTaskTab{Status: status})
	return err
}

// MarkConfirmed 任务完成
func (r *SweepTaskRepo) MarkConfirmed(ctx context.Context, taskID int64, txHash string, executedAt time.Time) error {
	_, err := r.q.SweepTaskTab.WithContext(ctx).
		Where(r.q.SweepTaskTab.ID.Eq(taskID), r.q.SweepTaskTab.Status.Neq(consts.TaskConfirmed)).
		Updates(model.SweepTaskTab{Status: consts.TaskConfirmed, TxHash: txHash, ExecutedAt: &executedAt})
	return err
}

// ListUnfinished 列出未完成任务（状态恢复/兜底）
func (r *SweepTaskRepo) ListUnfinished(ctx context.Context, limit int) ([]model.SweepTaskTab, error) {
	var rows []model.SweepTaskTab
	err := r.q.SweepTaskTab.WithContext(ctx).
		Where(r.q.SweepTaskTab.Status.In(consts.TaskPending, consts.TaskFueling, consts.TaskApproving, consts.TaskSweeping)).
		Order(r.q.SweepTaskTab.ID).Limit(limit).Scan(&rows)
	return rows, err
}

// ---- SweepTxRepo 归集链上交易（多 EOA → 一合约出口）----

type SweepTxRepo struct {
	db *gorm.DB
	q  *query.Query
}

// CreateOrNothing batch_id 唯一：插入成功返回 true；冲突（重复批次）返回 false 且不覆盖
func (r *SweepTxRepo) CreateOrNothing(ctx context.Context, row *model.SweepTxTab) (bool, error) {
	if err := r.q.SweepTxTab.WithContext(ctx).Create(row); err != nil {
		return false, nil // uk 冲突 = 重复批次拦截
	}
	return true, nil
}

func (r *SweepTxRepo) MarkStatus(ctx context.Context, batchID, txHash string, block int64, status string) error {
	upd := model.SweepTxTab{Status: status}
	if txHash != "" {
		upd.TxHash = txHash
	}
	if block > 0 {
		upd.BlockNumber = block
	}
	_, err := r.q.SweepTxTab.WithContext(ctx).
		Where(r.q.SweepTxTab.BatchID.Eq(batchID)).Updates(upd)
	return err
}

// ---- VaultRepo 入库任务 ----

type VaultRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *VaultRepo) Create(ctx context.Context, row *model.VaultTaskTab) error {
	row.GasPrice, row.Nonce = "0", 0 // numeric/int 零值兜底
	return r.q.VaultTaskTab.WithContext(ctx).Create(row)
}

func (r *VaultRepo) MarkConfirmed(ctx context.Context, vaultNo, txHash string, executedAt time.Time) error {
	_, err := r.q.VaultTaskTab.WithContext(ctx).
		Where(r.q.VaultTaskTab.VaultNo.Eq(vaultNo)).
		Updates(model.VaultTaskTab{Status: consts.VaultConfirmed, TxHash: txHash, ExecutedAt: &executedAt})
	return err
}

// ---- PayoutRepo 打款任务 ----

type PayoutRepo struct {
	db *gorm.DB
	q  *query.Query
}

// CreateOrGet batch_id 唯一：已存在返回已有任务（D2 重试死锁修复的落点）
func (r *PayoutRepo) CreateOrGet(ctx context.Context, row *model.PayoutTaskTab) (existing *model.PayoutTaskTab, created bool, err error) {
	if row.GasPrice == "" {
		row.GasPrice = "0" // NUMERIC 列空串非法（实签 gas 在签名阶段产生，此处仅占位）
	}
	if err = r.q.PayoutTaskTab.WithContext(ctx).Create(row); err == nil {
		return row, true, nil
	}
	got, gErr := r.q.PayoutTaskTab.WithContext(ctx).
		Where(r.q.PayoutTaskTab.BatchID.Eq(row.BatchID)).First()
	if gErr != nil {
		return nil, false, err
	}
	return got, false, nil
}

func (r *PayoutRepo) MarkConfirmed(ctx context.Context, batchID int64, txHash string) error {
	_, err := r.q.PayoutTaskTab.WithContext(ctx).
		Where(r.q.PayoutTaskTab.BatchID.Eq(batchID)).
		Updates(model.PayoutTaskTab{Status: consts.PayoutConfirmed, TxHash: txHash})
	return err
}

// ---- SettlementRepo 结算批次 ----

type SettlementRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *SettlementRepo) Create(ctx context.Context, row *model.SettlementBatchTab) error {
	row.GasCost = "0"
	return r.q.SettlementBatchTab.WithContext(ctx).Create(row)
}

func (r *SettlementRepo) GetByNo(ctx context.Context, batchNo string) (*model.SettlementBatchTab, error) {
	return r.q.SettlementBatchTab.WithContext(ctx).Where(r.q.SettlementBatchTab.BatchNo.Eq(batchNo)).First()
}

func (r *SettlementRepo) ListGenerated(ctx context.Context, limit int) ([]model.SettlementBatchTab, error) {
	var rows []model.SettlementBatchTab
	err := r.q.SettlementBatchTab.WithContext(ctx).
		Where(r.q.SettlementBatchTab.Status.Eq(consts.BatchGenerated)).
		Order(r.q.SettlementBatchTab.ID).Limit(limit).Scan(&rows)
	return rows, err
}

// MarkPaid GENERATED → PAID（打款已广播；未命中说明并发已被处理）
func (r *SettlementRepo) MarkPaid(ctx context.Context, id int64) (bool, error) {
	res, err := r.q.SettlementBatchTab.WithContext(ctx).
		Where(r.q.SettlementBatchTab.ID.Eq(id), r.q.SettlementBatchTab.Status.Eq(consts.BatchGenerated)).
		Updates(model.SettlementBatchTab{Status: consts.BatchPaid})
	if err != nil {
		return false, err
	}
	return res.RowsAffected > 0, nil
}

// RollbackToGenerated PAID → GENERATED（打款失败重试）
func (r *SettlementRepo) RollbackToGenerated(ctx context.Context, id int64) error {
	_, err := r.q.SettlementBatchTab.WithContext(ctx).
		Where(r.q.SettlementBatchTab.ID.Eq(id), r.q.SettlementBatchTab.Status.Eq(consts.BatchPaid)).
		Updates(model.SettlementBatchTab{Status: consts.BatchGenerated})
	return err
}

func (r *SettlementRepo) MarkConfirmed(ctx context.Context, id int64, executedAt time.Time) error {
	_, err := r.q.SettlementBatchTab.WithContext(ctx).
		Where(r.q.SettlementBatchTab.ID.Eq(id)).
		Updates(model.SettlementBatchTab{Status: consts.BatchConfirmed, ExecutedAt: &executedAt})
	return err
}

// ---- LedgerRepo 账本 ----

type LedgerRepo struct {
	db *gorm.DB
	q  *query.Query
}

// GetOrCreateForUpdate 事务内取/建账户（FOR UPDATE 防并发建户与余额并发）
func (r *LedgerRepo) GetOrCreateForUpdate(ctx context.Context, tx *gorm.DB, merchantID int64, acctType int16, currency string) (*model.LedgerAccountTab, error) {
	acct := &model.LedgerAccountTab{}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("merchant_id = ? AND account_type = ? AND currency = ?", merchantID, acctType, currency).
		First(acct).Error
	if err == nil {
		return acct, nil
	}
	newAcct := model.LedgerAccountTab{
		MerchantID: merchantID, AccountType: acctType, Currency: currency,
		PendingBalance: "0", AvailableBalance: "0", SettledBalance: "0",
	}
	if err := tx.WithContext(ctx).Create(&newAcct).Error; err != nil {
		if e2 := tx.WithContext(ctx).
			Where("merchant_id = ? AND account_type = ? AND currency = ?", merchantID, acctType, currency).
			First(acct).Error; e2 == nil {
			return acct, nil
		}
		return nil, err
	}
	return &newAcct, nil
}

// InsertEntry 追加分录（uk (entry_no, direction) 幂等）
func (r *LedgerRepo) InsertEntry(ctx context.Context, tx *gorm.DB, row *model.LedgerEntryTab) error {
	return tx.WithContext(ctx).Create(row).Error
}

// ShiftPending 余额层调整（delta 可正可负），回写新余额字符串
func (r *LedgerRepo) ShiftPending(ctx context.Context, tx *gorm.DB, accountID int64, newBalance string) error {
	return tx.WithContext(ctx).Model(&model.LedgerAccountTab{}).
		Where("id = ?", accountID).
		Updates(map[string]interface{}{"pending_balance": newBalance}).Error
}

// ShiftSettleAvailable 结算层流转：Available -= amt、Settled += amt
func (r *LedgerRepo) ShiftSettleAvailable(ctx context.Context, tx *gorm.DB, accountID int64, newAvailable, newSettled string) error {
	return tx.WithContext(ctx).Model(&model.LedgerAccountTab{}).
		Where("id = ?", accountID).
		Updates(map[string]interface{}{"available_balance": newAvailable, "settled_balance": newSettled}).Error
}

// MerchantPendingRows 商户 pending>0 的账户（结算批次生成输入）
type MerchantPendingRow struct {
	MerchantID int64  `gorm:"column:merchant_id"`
	Currency   string `gorm:"column:currency"`
	Pending    string `gorm:"column:pending"`
}

func (r *LedgerRepo) MerchantPendingRows(ctx context.Context) ([]MerchantPendingRow, error) {
	var rows []MerchantPendingRow
	err := r.db.WithContext(ctx).Raw(`
		SELECT merchant_id, currency, pending_balance::text AS pending
		FROM ledger_account_tab
		WHERE account_type = ? AND merchant_id > 0 AND pending_balance > 0`,
		consts.AcctMerchant).Scan(&rows).Error
	return rows, err
}

// SumMerchantFee 商户手续费汇总（经 account 关联 currency 口径）
func (r *LedgerRepo) SumMerchantFee(ctx context.Context, merchantID int64, currency string) (string, error) {
	var sum string
	err := r.db.WithContext(ctx).Raw(`
		SELECT COALESCE(SUM(e.amount),0)::text FROM ledger_entry_tab e
		JOIN ledger_account_tab a ON a.id = e.account_id
		WHERE e.merchant_id = ? AND e.entry_type = ? AND e.direction = ? AND a.currency = ?`,
		merchantID, consts.EntryFeeDeduct, consts.DirectionDebit, currency).Row().Scan(&sum)
	return sum, err
}

// PendingToAvailable pending 全额流转 available
func (r *LedgerRepo) PendingToAvailable(ctx context.Context, merchantID int64, currency, amount string) error {
	return r.db.WithContext(ctx).Exec(`UPDATE ledger_account_tab
		SET pending_balance = pending_balance - ?, available_balance = available_balance + ?, updated_at = now()
		WHERE merchant_id = ? AND account_type = ? AND currency = ?`,
		amount, amount, merchantID, consts.AcctMerchant, currency).Error
}

// ReconcileTotals 对账：Σ借/Σ贷 + 负余额账户数
func (r *LedgerRepo) ReconcileTotals(ctx context.Context) (debit, credit string, negAccounts int64, err error) {
	if err = r.db.WithContext(ctx).Raw(
		`SELECT COALESCE(SUM(amount),0)::text FROM ledger_entry_tab WHERE direction = ?`,
		consts.DirectionDebit).Row().Scan(&debit); err != nil {
		return
	}
	if err = r.db.WithContext(ctx).Raw(
		`SELECT COALESCE(SUM(amount),0)::text FROM ledger_entry_tab WHERE direction = ?`,
		consts.DirectionCredit).Row().Scan(&credit); err != nil {
		return
	}
	err = r.db.WithContext(ctx).Raw(
		`SELECT count(*) FROM ledger_account_tab WHERE pending_balance < 0 OR available_balance < 0 OR settled_balance < 0`).Row().Scan(&negAccounts)
	return
}

// ---- TokenRepo 代币元数据 ----

type TokenRepo struct {
	db *gorm.DB
	q  *query.Query
}

func (r *TokenRepo) ListEnabled(ctx context.Context, chainID int64) ([]*model.TokenMetaTab, error) {
	q := r.q.TokenMetaTab.WithContext(ctx).Where(r.q.TokenMetaTab.Enabled.Eq(1)).Order(r.q.TokenMetaTab.ID)
	if chainID > 0 {
		q = q.Where(r.q.TokenMetaTab.ChainID.Eq(chainID))
	}
	return q.Find()
}

func (r *TokenRepo) ExistsEnabled(ctx context.Context, tokenAddr string) (bool, error) {
	cnt, err := r.q.TokenMetaTab.WithContext(ctx).
		Where(r.q.TokenMetaTab.TokenAddr.Eq(tokenAddr), r.q.TokenMetaTab.Enabled.Eq(1)).Count()
	return cnt > 0, err
}

// ---- ReconcileRepo 对账结果（td_v3 §4.9：结果落库+告警；append-only）----

type ReconcileRepo struct {
	db *gorm.DB
	q  *query.Query
}

// Insert 追加一条对账结果（每次 reconcileOnce 一行）
func (r *ReconcileRepo) Insert(ctx context.Context, row *model.ReconcileResultTab) error {
	return r.q.ReconcileResultTab.WithContext(ctx).Create(row)
}

// Latest 最新一条对账结果（无记录返回 nil）
func (r *ReconcileRepo) Latest(ctx context.Context) (*model.ReconcileResultTab, error) {
	row, err := r.q.ReconcileResultTab.WithContext(ctx).
		Order(r.q.ReconcileResultTab.ID.Desc()).First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row, nil
}

// UnbalancedToday 当日存在不平账结果（wallet_svr 结算批次冻结依据，td_v3 §4.9）
func (r *ReconcileRepo) UnbalancedToday(ctx context.Context, now time.Time) (bool, error) {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cnt, err := r.q.ReconcileResultTab.WithContext(ctx).
		Where(r.q.ReconcileResultTab.Balanced.Is(false),
			r.q.ReconcileResultTab.RanAt.Gte(dayStart)).
		Count()
	if err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// ---- CheckpointRepo 扫链检查点 ----

type CheckpointRepo struct {
	db *gorm.DB
	q  *query.Query
}

// GetOrInit 取检查点；不存在时初始化为 start（start<=0 时取 target）并返回 nil
func (r *CheckpointRepo) GetOrInit(ctx context.Context, chainID, start, target int64) (*model.ChainCheckpointTab, error) {
	q := r.q
	cp, err := q.ChainCheckpointTab.WithContext(ctx).
		Where(q.ChainCheckpointTab.ChainID.Eq(chainID)).First()
	if err == nil {
		return cp, nil
	}
	cp = &model.ChainCheckpointTab{ChainID: chainID, LastBlock: start}
	if start <= 0 {
		cp.LastBlock = target
	}
	if err := q.ChainCheckpointTab.WithContext(ctx).Create(cp); err != nil {
		return nil, err
	}
	return nil, nil // 约定：nil = 本轮只做初始化
}

// Advance CAS 推进（防并发回退）
func (r *CheckpointRepo) Advance(ctx context.Context, chainID, fromBlock, toBlock int64) error {
	_, err := r.q.ChainCheckpointTab.WithContext(ctx).
		Where(r.q.ChainCheckpointTab.ChainID.Eq(chainID),
			r.q.ChainCheckpointTab.LastBlock.Eq(fromBlock)).
		Updates(model.ChainCheckpointTab{LastBlock: toBlock})
	return err
}

// ---- SweepBackfill 归集兜底（wallet_svr）：sweep_tx CONFIRMED 而地址未推进的批次 ----

// ListStaleConfirmedBatches 超时未推进的已确认归集批次
func (r *SweepTxRepo) ListStaleConfirmedBatches(ctx context.Context, limit int) ([]model.SweepTxTab, error) {
	var rows []model.SweepTxTab
	err := r.db.WithContext(ctx).Raw(`
		SELECT batch_id, from_addrs FROM sweep_tx_tab
		WHERE status = ? AND updated_at < now() - interval '60 seconds'
		  AND NOT EXISTS (
		    SELECT 1 FROM address_pool_tab a
		    WHERE a.parent_addr <> '' AND a.status = ?
		      AND a.addr IN (SELECT jsonb_array_elements_text(from_addrs::jsonb))
		  )
		ORDER BY id DESC LIMIT ?`,
		consts.SweepTxConfirmed, consts.AddrSweeped, limit).Scan(&rows).Error
	return rows, err
}

// ---- Sweep 归集聚合查询（chain_svr collectPending 输入）----

// PendingSweepRow 可归集明细（订单 CONFIRMED 且地址 BOUND 的聚合）
type PendingSweepRow struct {
	AddressID   int64  `gorm:"column:address_id"`
	Addr        string `gorm:"column:addr"`
	ParentAddr  string `gorm:"column:parent_addr"`
	DeriveIndex int64  `gorm:"column:derive_index"`
	TokenAddr   string `gorm:"column:token_addr"`
	PayID       string `gorm:"column:pay_id"`
	Total       string `gorm:"column:total"`
}

// CollectPending 归集聚合（tokens 数组走 IN 展开）
func (r *SweepTaskRepo) CollectPending(ctx context.Context, tokens []string) *gorm.DB {
	return r.db.WithContext(ctx).Raw(`
		SELECT a.id AS address_id, a.addr, a.parent_addr, a.derive_index,
		       p.token_addr, p.pay_id, SUM(p.paid_amount)::text AS total
		FROM payments_tab p
		JOIN address_pool_tab a ON a.id = p.address_id
		WHERE p.status = ? AND p.paid_amount > 0 AND a.status = ?
		  AND a.parent_addr <> '' AND p.token_addr IN (?)
		GROUP BY a.id, a.addr, a.parent_addr, a.derive_index, p.token_addr, p.pay_id
		ORDER BY a.id`,
		consts.PayStatusConfirmed, consts.AddrBound, tokens)
}
