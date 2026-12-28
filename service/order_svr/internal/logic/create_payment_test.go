package logic

// CreatePayment 建单校验集成测试（真 PG，本机 cpay_db，与 etc/*.yaml 同 DSN）。
// 覆盖（D4：token 校验）：空 token / 未登记或未启用 token → 拒绝；idem_key 命中 → 返回原单。
// 只覆盖不依赖 wallet_svr RPC 的分支（幂等查询与 token 校验在建地址之前）；
// 全链建单（AcquireAddress→落库）由 e2e 覆盖。

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"
	order "coin-pay/service/order_svr/order"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const testDSN = "host=127.0.0.1 port=5432 user=postgres dbname=cpay_db sslmode=disable TimeZone=Asia/Shanghai"

func newTestLogic(t *testing.T) (*gorm.DB, *CreatePaymentLogic) {
	t.Helper()
	db, err := gorm.Open(postgres.Open(testDSN), &gorm.Config{})
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	q := query.Use(db)
	d := &deps.Deps{Query: q, Repos: repo.New(db, q)}
	l := NewCreatePaymentLogic(t.Context(), &svc.ServiceContext{DB: db}, d)
	return db, l
}

func idemFixture(t *testing.T, db *gorm.DB) string {
	t.Helper()
	pfx := fmt.Sprintf("tok-t-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		db.Exec(`DELETE FROM payments_tab WHERE idem_key LIKE ?`, pfx+"%")
	})
	return pfx
}

// 1. 空 token → "token_addr required"
func TestCreatePaymentTokenRequired(t *testing.T) {
	db, l := newTestLogic(t)
	pfx := idemFixture(t, db)

	_, err := l.CreatePayment(orderReqForTest(pfx, ""))
	if err == nil || !strings.Contains(err.Error(), "token_addr required") {
		t.Fatalf("err=%v, want token_addr required", err)
	}
}

// 2. 未登记 token → "unsupported token"
func TestCreatePaymentUnsupportedToken(t *testing.T) {
	db, l := newTestLogic(t)
	pfx := idemFixture(t, db)

	_, err := l.CreatePayment(orderReqForTest(pfx, "0xdead"+fmt.Sprintf("%040d", time.Now().UnixNano()%99999)))
	if err == nil || !strings.Contains(err.Error(), "unsupported token") {
		t.Fatalf("err=%v, want unsupported token", err)
	}
}

// 3. idem_key 命中 → 直接返回原单（token 校验之前，不触 RPC）
func TestCreatePaymentIdempotentHit(t *testing.T) {
	db, l := newTestLogic(t)
	pfx := idemFixture(t, db)

	seed := &model.PaymentsTab{
		PayID: pfx + "-pay", MerchantID: 99002, MerchantOrderNo: pfx + "-order",
		IdemKey: pfx, ChainID: 31337, TokenAddr: "0xseeded-token",
		ExpectedAmount: "1.5", PaidAmount: "0", Status: consts.PayStatusWaitingPayment,
	}
	if err := db.Create(seed).Error; err != nil {
		t.Fatalf("seed payment: %v", err)
	}

	resp, err := l.CreatePayment(orderReqForTest(pfx, "0xanything"))
	if err != nil {
		t.Fatalf("idem hit: %v", err)
	}
	if resp.PayId != seed.PayID || resp.Status != consts.PayStatusWaitingPayment {
		t.Fatalf("resp=%+v, want 原单 %s", resp, seed.PayID)
	}
}

func orderReqForTest(idemKey, token string) *order.CreatePaymentReq {
	return &order.CreatePaymentReq{
		IdemKey:   idemKey,
		TokenAddr: token,
		ChainId:   31337,
		Amount:    "1.5",
	}
}
