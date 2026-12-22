package cron

// expireOnce 全链路管线测试：真 PG，验证 svc.Config + deps.Repos 注入后
// 三步扫描（EXPIRE → CLOSE → 地址冷却）按序生效（td_v3 §0.2）。
// 数据隔离：pay_id 前缀 cron-c-<unixnano>，t.Cleanup 清理。
import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	orderconfig "coin-pay/service/order_svr/internal/config"
	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const cronTestDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

// TestExpireOncePipeline 缓冲期已过的过期单：一轮 expireOnce 直接走完
// WAITING → EXPIRED → CLOSED → 地址冷却（expire_at 早于 buffer 阈值时允许同轮收敛）
func TestExpireOncePipeline(t *testing.T) {
	db, err := gorm.Open(postgres.Open(cronTestDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	q := query.Use(db)
	repos := repo.New(db, q)

	pfx := fmt.Sprintf("cron-c-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec(`DELETE FROM address_pool_tab WHERE bound_pay_id LIKE ?`, pfx+"%")
		db.Exec(`DELETE FROM payments_tab WHERE pay_id LIKE ?`, pfx+"%")
	})

	ctx := context.Background()
	now := time.Now()

	// p1：expire_at=2h 前 → 一轮内 EXPIRED→CLOSED
	p1 := &model.PaymentsTab{
		PayID: pfx + "-p1", MerchantID: 99002, IdemKey: pfx + "-p1",
		Status: consts.PayStatusWaitingPayment, ExpireAt: ptr(now.Add(-2 * time.Hour)),
		ExpectedAmount: "0", PaidAmount: "0",
	}
	// p2：expire_at=10m 前（缓冲 30m 未过）→ 本轮仅 EXPIRED
	p2 := &model.PaymentsTab{
		PayID: pfx + "-p2", MerchantID: 99002, IdemKey: pfx + "-p2",
		Status: consts.PayStatusWaitingPayment, ExpireAt: ptr(now.Add(-10 * time.Minute)),
		ExpectedAmount: "0", PaidAmount: "0",
	}
	// p3：未过期 → 本轮不动
	p3 := &model.PaymentsTab{
		PayID: pfx + "-p3", MerchantID: 99002, IdemKey: pfx + "-p3",
		Status: consts.PayStatusWaitingPayment, ExpireAt: ptr(now.Add(30 * time.Minute)),
		ExpectedAmount: "0", PaidAmount: "0",
	}
	for _, p := range []*model.PaymentsTab{p1, p2, p3} {
		if err := repos.Payment.Create(ctx, p); err != nil {
			t.Fatalf("seed %s: %v", p.PayID, err)
		}
	}
	// p1 的绑定地址（addr 限 42 字符内，纳秒保证唯一）
	nano := time.Now().UnixNano()
	addr := &model.AddressPoolTab{
		ChainID: 991, ParentAddr: "0xpa" + strconv.FormatInt(nano, 16), DeriveIndex: nano,
		Addr:   "0xad" + strconv.FormatInt(nano, 16),
		Status: consts.AddrBound, BoundPayID: p1.PayID,
		Balance: "0", NativeBalance: "0",
	}
	if err := db.Create(addr).Error; err != nil {
		t.Fatalf("seed addr: %v", err)
	}

	svcCtx := &svc.ServiceContext{Config: orderconfig.Config{
		ScanBufferMinutes: 30, ScanIntervalMs: 10000,
	}}
	d := &deps.Deps{Repos: repos}
	expireOnce(ctx, svcCtx, d)

	assertPayStatus := func(payID, want string) {
		t.Helper()
		p, err := repos.Payment.GetByPayID(ctx, payID)
		if err != nil {
			t.Fatalf("load %s: %v", payID, err)
		}
		if p.Status != want {
			t.Fatalf("%s status=%s, want %s", payID, p.Status, want)
		}
	}

	assertPayStatus(p1.PayID, consts.PayStatusClosed)
	got1, _ := repos.Payment.GetByPayID(ctx, p1.PayID)
	if got1.ClosedAt == nil {
		t.Fatal("p1 应有 closed_at")
	}

	assertPayStatus(p2.PayID, consts.PayStatusExpired) // 缓冲期内只到 EXPIRED
	assertPayStatus(p3.PayID, consts.PayStatusWaitingPayment)

	var gotAddr model.AddressPoolTab
	if err := db.Where("id = ?", addr.ID).First(&gotAddr).Error; err != nil {
		t.Fatalf("load addr: %v", err)
	}
	if gotAddr.ReuseReadyAt == nil {
		t.Fatal("p1 地址应有 reuse_ready_at")
	}
	if want := got1.ClosedAt.Add(30 * time.Minute); gotAddr.ReuseReadyAt.Sub(want) < -time.Second || gotAddr.ReuseReadyAt.Sub(want) > time.Second {
		t.Fatalf("冷却值=%v, want ≈%v", gotAddr.ReuseReadyAt, want)
	}
}

func ptr(t time.Time) *time.Time { return &t }
