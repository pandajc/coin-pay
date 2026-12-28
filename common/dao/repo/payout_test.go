package repo

// PayoutRepo / SettlementRepo 集成测试（真 PG，本机 cpay_db）：打款 worker 的 DB 状态核。
// 覆盖（D4：打款 worker——链上签名/广播部分依赖 anvil，由 e2e 覆盖，这里测 DB 侧语义）：
//  1. PayoutRepo.CreateOrGet  batch_id 唯一幂等：新建返回 created=true；重复调用复用
//     已有 PENDING 任务（D2 重试死锁修复语义），gas_price 空串归一 "0"
//  2. SettlementRepo 批次状态机：GENERATED→PAID→(打款失败)→GENERATED→PAID→CONFIRMED，
//     CAS 语义（非 GENERATED 时 MarkPaid 不命中）
import (
	"fmt"
	"testing"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"

	"gorm.io/gorm"
)

func payoutFixture(t *testing.T, db *gorm.DB) string {
	t.Helper()
	pfx := fmt.Sprintf("payout-t-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec(`DELETE FROM payout_task_tab WHERE batch_id IN (SELECT id FROM settlement_batch_tab WHERE batch_no LIKE ?)`, pfx+"%")
		db.Exec(`DELETE FROM settlement_batch_tab WHERE batch_no LIKE ?`, pfx+"%")
	})
	return pfx
}

func mkBatch(pfx, suffix string) *model.SettlementBatchTab {
	return &model.SettlementBatchTab{
		BatchNo: pfx + "-" + suffix, MerchantID: 99004, TokenAddr: "0xpayout-test-token",
		TotalAmount: "10.05", FeeAmount: "0.05", NetAmount: "10", GasCost: "0",
		Status: consts.BatchGenerated,
	}
}

// 1. CreateOrGet：新建 / 复用 / gas_price 归一
func TestPayoutCreateOrGet(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := payoutFixture(t, db)

	batch := mkBatch(pfx, "b1")
	if err := db.Create(batch).Error; err != nil {
		t.Fatalf("seed batch: %v", err)
	}

	first, created, err := repos.Payout.CreateOrGet(t.Context(), &model.PayoutTaskTab{
		BatchID: batch.ID, MerchantID: batch.MerchantID, ChainID: 31337,
		TokenAddr: batch.TokenAddr, ToAddr: "0xmerchant-payout", Amount: batch.NetAmount,
		Status: consts.PayoutPending,
	})
	if err != nil || !created {
		t.Fatalf("first create: created=%v err=%v", created, err)
	}
	if first.GasPrice != "0" {
		t.Fatalf("gas_price=%q, want 归一 0", first.GasPrice)
	}

	// 重复建（重试路径）：复用已有 PENDING 任务，不新插行
	second, created2, err := repos.Payout.CreateOrGet(t.Context(), &model.PayoutTaskTab{
		BatchID: batch.ID, MerchantID: batch.MerchantID, ChainID: 31337,
		TokenAddr: batch.TokenAddr, ToAddr: "0xmerchant-payout", Amount: batch.NetAmount,
		Status: consts.PayoutPending,
	})
	if err != nil || created2 {
		t.Fatalf("re-create: created=%v err=%v（want 复用）", created2, err)
	}
	if second.ID != first.ID || second.Status != consts.PayoutPending {
		t.Fatalf("reuse task id=%d status=%s, want 同一 PENDING 任务 id=%d", second.ID, second.Status, first.ID)
	}
}

// 2. 批次状态机：GENERATED→PAID→GENERATED（回滚）→PAID→CONFIRMED；CAS 不命中不误转
func TestSettlementBatchTransitions(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := payoutFixture(t, db)

	batch := mkBatch(pfx, "b2")
	if err := db.Create(batch).Error; err != nil {
		t.Fatalf("seed batch: %v", err)
	}

	// MarkPaid 仅 GENERATED 命中
	if ok, err := repos.Batch.MarkPaid(t.Context(), batch.ID); err != nil || !ok {
		t.Fatalf("mark paid: ok=%v err=%v", ok, err)
	}
	if ok, _ := repos.Batch.MarkPaid(t.Context(), batch.ID); ok {
		t.Fatal("PAID 状态重复 MarkPaid 不应命中（CAS）")
	}
	// 打款失败回滚 PAID → GENERATED
	if err := repos.Batch.RollbackToGenerated(t.Context(), batch.ID); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if got := getBatch(t, db, batch.ID); got.Status != consts.BatchGenerated {
		t.Fatalf("after rollback status=%s, want GENERATED", got.Status)
	}
	// 重试成功路径：PAID → CONFIRMED
	if _, err := repos.Batch.MarkPaid(t.Context(), batch.ID); err != nil {
		t.Fatalf("re mark paid: %v", err)
	}
	now := time.Now()
	if err := repos.Batch.MarkConfirmed(t.Context(), batch.ID, now); err != nil {
		t.Fatalf("mark confirmed: %v", err)
	}
	got := getBatch(t, db, batch.ID)
	if got.Status != consts.BatchConfirmed || got.ExecutedAt == nil {
		t.Fatalf("status=%s executed_at=%v, want CONFIRMED+时间", got.Status, got.ExecutedAt)
	}
}

// 3. 打款确认：payout task MarkConfirmed（batch 粒度）
func TestPayoutMarkConfirmed(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := payoutFixture(t, db)

	batch := mkBatch(pfx, "b3")
	if err := db.Create(batch).Error; err != nil {
		t.Fatalf("seed batch: %v", err)
	}
	task, _, err := repos.Payout.CreateOrGet(t.Context(), &model.PayoutTaskTab{
		BatchID: batch.ID, MerchantID: batch.MerchantID, ChainID: 31337,
		TokenAddr: batch.TokenAddr, ToAddr: "0xmerchant-payout", Amount: batch.NetAmount,
		Status: consts.PayoutPending,
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if err := repos.Payout.MarkConfirmed(t.Context(), batch.ID, "0x-tx-"+pfx); err != nil {
		t.Fatalf("mark confirmed: %v", err)
	}
	var got model.PayoutTaskTab
	if err := db.Where("id = ?", task.ID).First(&got).Error; err != nil {
		t.Fatalf("load task: %v", err)
	}
	if got.Status != consts.PayoutConfirmed || got.TxHash != "0x-tx-"+pfx {
		t.Fatalf("task status=%s tx=%s, want CONFIRMED+哈希", got.Status, got.TxHash)
	}
}

func getBatch(t *testing.T, db *gorm.DB, id int64) *model.SettlementBatchTab {
	t.Helper()
	var b model.SettlementBatchTab
	if err := db.Where("id = ?", id).First(&b).Error; err != nil {
		t.Fatalf("load batch: %v", err)
	}
	return &b
}
