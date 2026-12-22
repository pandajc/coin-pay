package repo

// PaymentRepo 过期扫描三方法集成测试（真 PG，本机 cpay_db，与 etc/*.yaml 同 DSN）。
// 数据隔离：pay_id 统一前缀 cron-t-<unixnano>，t.Cleanup 清理；不触碰开发数据。
// 覆盖（td_v3 §0.2/§8.1）：
//  1. ExpireOverdue      WAITING+超窗 → EXPIRED（未超窗/其他状态不动）
//  2. CloseExpired       EXPIRED+缓冲过 → CLOSED+closed_at（缓冲期内不动）
//  3. SetClosedAddrCooldown  CLOSED 的绑定地址 reuse_ready_at = closed_at+buffer（幂等，非 CLOSED 不动）
//  4. 全生命周期 + Revive 复活竞争：EXPIRED 被 Revive 后 CloseExpired 不得关单
import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

func newTestRepos(t *testing.T) (*Repos, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(postgres.Open(testDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	return New(db, query.Use(db)), db
}

// fixture 每个测试独立的唯一前缀 + 清理
func fixture(t *testing.T, db *gorm.DB) string {
	t.Helper()
	pfx := fmt.Sprintf("cron-t-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec(`DELETE FROM address_pool_tab WHERE bound_pay_id LIKE ?`, pfx+"%")
		db.Exec(`DELETE FROM payments_tab WHERE pay_id LIKE ?`, pfx+"%")
	})
	return pfx
}

func mkPayment(pfx, suffix, status string, expireAt *time.Time) *model.PaymentsTab {
	return &model.PaymentsTab{
		PayID:      pfx + "-" + suffix,
		MerchantID: 99001,
		IdemKey:    pfx + "-" + suffix, // 唯一索引
		Status:     status,
		ExpireAt:   expireAt,
		// NUMERIC 列空串非法，给零值
		ExpectedAmount: "0",
		PaidAmount:     "0",
	}
}

// mustAddr 建一条 BOUND 测试地址（derive_index 用纳秒保证 (chain_id,parent,derive) 唯一；addr 限 42 字符内）
func mustAddr(t *testing.T, db *gorm.DB, pfx, payID string, status int16) model.AddressPoolTab {
	t.Helper()
	nano := time.Now().UnixNano()
	row := model.AddressPoolTab{
		ChainID:     990,
		ParentAddr:  "0xpa" + strconv.FormatInt(nano, 16),
		DeriveIndex: nano,
		Addr:        "0xad" + strconv.FormatInt(nano, 16),
		Status:      status,
		BoundPayID:  payID,
		Balance:     "0", NativeBalance: "0",
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("create addr: %v", err)
	}
	return row
}

// 1. ExpireOverdue：仅"WAITING 且已超窗"置 EXPIRED
func TestExpireOverdue(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := fixture(t, db)
	ctx := context.Background()
	now := time.Now()

	overdue := mkPayment(pfx, "overdue", consts.PayStatusWaitingPayment, ptrTime(now.Add(-10*time.Minute)))
	fresh := mkPayment(pfx, "fresh", consts.PayStatusWaitingPayment, ptrTime(now.Add(10*time.Minute)))
	confirmed := mkPayment(pfx, "confirmed", consts.PayStatusConfirmed, ptrTime(now.Add(-10*time.Minute)))
	for _, p := range []*model.PaymentsTab{overdue, fresh, confirmed} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	n, err := repos.Payment.ExpireOverdue(ctx)
	if err != nil {
		t.Fatalf("ExpireOverdue: %v", err)
	}
	if n != 1 {
		t.Fatalf("count=%d, want 1", n)
	}
	assertStatus(t, repos, overdue.PayID, consts.PayStatusExpired)
	assertStatus(t, repos, fresh.PayID, consts.PayStatusWaitingPayment)    // 未超窗不动
	assertStatus(t, repos, confirmed.PayID, consts.PayStatusConfirmed)     // 其他状态不动
	if confirmed.ClosedAt != nil {
		t.Fatal("confirmed 不应有 closed_at")
	}
}

// 2. CloseExpired：仅"EXPIRED 且 expire_at+buffer 已过"置 CLOSED + closed_at
func TestCloseExpired(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := fixture(t, db)
	ctx := context.Background()
	now := time.Now()
	const buf = int64(30)

	longAgo := mkPayment(pfx, "long-ago", consts.PayStatusExpired, ptrTime(now.Add(-2*time.Hour)))
	inBuffer := mkPayment(pfx, "in-buffer", consts.PayStatusExpired, ptrTime(now.Add(-10*time.Minute)))
	waiting := mkPayment(pfx, "waiting", consts.PayStatusWaitingPayment, ptrTime(now.Add(-2*time.Hour)))
	for _, p := range []*model.PaymentsTab{longAgo, inBuffer, waiting} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	n, err := repos.Payment.CloseExpired(ctx, buf)
	if err != nil {
		t.Fatalf("CloseExpired: %v", err)
	}
	if n != 1 {
		t.Fatalf("count=%d, want 1", n)
	}
	closed := getPayment(t, repos, longAgo.PayID)
	if closed.Status != consts.PayStatusClosed {
		t.Fatalf("long-ago status=%s, want CLOSED", closed.Status)
	}
	if closed.ClosedAt == nil {
		t.Fatal("CLOSED 单应有 closed_at")
	}
	if getPayment(t, repos, inBuffer.PayID).Status != consts.PayStatusExpired {
		t.Fatal("缓冲期内不得关单")
	}
	if getPayment(t, repos, waiting.PayID).Status != consts.PayStatusWaitingPayment {
		t.Fatal("WAITING 不得被 CloseExpired 触碰")
	}
}

// 3. SetClosedAddrCooldown：CLOSED 的绑定地址置 reuse_ready_at=closed_at+buffer；幂等；非 CLOSED 不动
func TestSetClosedAddrCooldown(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := fixture(t, db)
	ctx := context.Background()
	now := time.Now()
	const buf = int64(30)

	closedAt := now.Add(-2 * time.Hour) // 关单时刻（与 now 拉开差距以便断言）
	closedPay := mkPayment(pfx, "closed", consts.PayStatusClosed, ptrTime(now.Add(-3 * time.Hour)))
	closedPay.ClosedAt = &closedAt
	canceledPay := mkPayment(pfx, "canceled", consts.PayStatusCanceled, ptrTime(now.Add(-3 * time.Hour)))
	canceledPay.ClosedAt = &closedAt
	expiredPay := mkPayment(pfx, "expired", consts.PayStatusExpired, ptrTime(now.Add(-2 * time.Hour)))
	for _, p := range []*model.PaymentsTab{closedPay, canceledPay, expiredPay} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	a1 := mustAddr(t, db, pfx, closedPay.PayID, consts.AddrBound)    // 无冷却值 → 应补
	a4 := mustAddr(t, db, pfx, canceledPay.PayID, consts.AddrBound)  // CANCELED 单 → 也应补
	a2 := mustAddr(t, db, pfx, closedPay.PayID, consts.AddrBound) // 已有冷却值 → 幂等不动
	preExisting := now.Add(-1 * time.Hour)
	a2.ReuseReadyAt = &preExisting
	if err := db.Save(&a2).Error; err != nil {
		t.Fatalf("seed a2: %v", err)
	}
	a3 := mustAddr(t, db, pfx, expiredPay.PayID, consts.AddrBound) // 非 CLOSED 商单

	n, err := repos.Payment.SetClosedAddrCooldown(ctx, buf)
	if err != nil {
		t.Fatalf("SetClosedAddrCooldown: %v", err)
	}
	if n != 2 {
		t.Fatalf("count=%d, want 2（a1 CLOSED + a4 CANCELED）", n)
	}

	var got1, got2, got3, got4 model.AddressPoolTab
	for i, id := range []int64{a1.ID, a2.ID, a3.ID, a4.ID} {
		dst := []*model.AddressPoolTab{&got1, &got2, &got3, &got4}[i]
		if err := db.Where("id = ?", id).First(dst).Error; err != nil {
			t.Fatalf("load addr %d: %v", id, err)
		}
	}
	// a4：CANCELED 单地址同样进冷却
	if got4.ReuseReadyAt == nil {
		t.Fatal("CANCELED 单地址应有 reuse_ready_at")
	}
	// a1：新置值 = closed_at + buffer（±1s 容差）
	if got1.ReuseReadyAt == nil {
		t.Fatal("CLOSED 单地址应有 reuse_ready_at")
	}
	wantAt := closedAt.Add(time.Duration(buf) * time.Minute)
	if diff := got1.ReuseReadyAt.Sub(wantAt); diff < -time.Second || diff > time.Second {
		t.Fatalf("a1 reuse_ready_at=%v, want ≈%v", got1.ReuseReadyAt, wantAt)
	}
	// a2：原值不被改写（幂等）；PG TIMESTAMPTZ 微秒精度，1s 容差比较
	if got2.ReuseReadyAt == nil {
		t.Fatal("a2 reuse_ready_at 丢失")
	}
	if d := got2.ReuseReadyAt.Sub(preExisting); d > time.Second || d < -time.Second {
		t.Fatalf("a2 原冷却值被改写: got %v, want ≈%v", got2.ReuseReadyAt, preExisting)
	}
	// a3：EXPIRED 商单地址不动
	if got3.ReuseReadyAt != nil {
		t.Fatal("EXPIRED 单地址不得置冷却")
	}
}

// 4. 全生命周期 + 复活竞争：
//    A: WAITING(超窗) → EXPIRED → (缓冲过) CLOSED → 地址冷却
//    B: WAITING(超窗) → EXPIRED → Revive 复活 CONFIRMED(late_flag=1) → CloseExpired 不得关单
func TestLifecycleAndReviveRace(t *testing.T) {
	repos, db := newTestRepos(t)
	pfx := fixture(t, db)
	ctx := context.Background()
	now := time.Now()
	const buf = int64(30)

	a := mkPayment(pfx, "a", consts.PayStatusWaitingPayment, ptrTime(now.Add(-2*time.Hour)))
	b := mkPayment(pfx, "b", consts.PayStatusWaitingPayment, ptrTime(now.Add(-2*time.Hour)))
	for _, p := range []*model.PaymentsTab{a, b} {
		if err := db.Create(p).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	addrA := mustAddr(t, db, pfx, a.PayID, consts.AddrBound)

	// round 1：双双过期
	if n, err := repos.Payment.ExpireOverdue(ctx); err != nil || n != 2 {
		t.Fatalf("expire: n=%d err=%v, want 2", n, err)
	}
	assertStatus(t, repos, a.PayID, consts.PayStatusExpired)
	assertStatus(t, repos, b.PayID, consts.PayStatusExpired)

	// B 在缓冲期内被链上确认复活
	ok, err := repos.Payment.Revive(ctx, b.PayID, "0x-tx-"+pfx, "1.5")
	if err != nil || !ok {
		t.Fatalf("revive: ok=%v err=%v", ok, err)
	}
	gotB := getPayment(t, repos, b.PayID)
	if gotB.Status != consts.PayStatusConfirmed || gotB.LateFlag != 1 {
		t.Fatalf("b status=%s late=%d, want CONFIRMED/1", gotB.Status, gotB.LateFlag)
	}

	// round 2：缓冲期已过（expire_at=2h 前）→ A 关单，B 已 CONFIRMED 不受影响
	if n, err := repos.Payment.CloseExpired(ctx, buf); err != nil || n != 1 {
		t.Fatalf("close: n=%d err=%v, want 1", n, err)
	}
	assertStatus(t, repos, a.PayID, consts.PayStatusClosed)
	assertStatus(t, repos, b.PayID, consts.PayStatusConfirmed)

	// round 3：A 的地址进冷却
	if n, err := repos.Payment.SetClosedAddrCooldown(ctx, buf); err != nil || n != 1 {
		t.Fatalf("cooldown: n=%d err=%v, want 1", n, err)
	}
	var gotA model.AddressPoolTab
	if err := db.Where("id = ?", addrA.ID).First(&gotA).Error; err != nil {
		t.Fatalf("load addr: %v", err)
	}
	if gotA.ReuseReadyAt == nil {
		t.Fatal("A 地址应有 reuse_ready_at")
	}
}

// ---- helpers ----

func ptrTime(t time.Time) *time.Time { return &t }

func getPayment(t *testing.T, repos *Repos, payID string) *model.PaymentsTab {
	t.Helper()
	p, err := repos.Payment.GetByPayID(context.Background(), payID)
	if err != nil {
		t.Fatalf("load %s: %v", payID, err)
	}
	return p
}

func assertStatus(t *testing.T, repos *Repos, payID, want string) {
	t.Helper()
	if got := getPayment(t, repos, payID).Status; got != want {
		t.Fatalf("%s status=%s, want %s", payID, got, want)
	}
}
