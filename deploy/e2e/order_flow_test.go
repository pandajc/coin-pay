// 下单主流程集成测试（td_v3 §10/§11）
//
// 前置：api_svr(:8081)、order_svr(:8082)、wallet_svr(:8083) 已启动；
//
//	merchant_app(:8089) 可选——未启动时相关用例自动 t.Skip。
//
// 运行：go test ./deploy/e2e/ -v
//
// 注意：本测试只走 HTTP 接口断言，不直接读写数据库（数据核对走 dbx，见 td_v3 工具约定）。
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	coinhmac "coin-pay/common/hmac"
)

const (
	apiBase      = "http://127.0.0.1:8081"
	merchantApp  = "http://127.0.0.1:8089"
	merchantKey  = "mk_7dff036d9b4cbe9d4a883c32abaa30b2"
	merchantSec  = "ms_acbec7c9600884d81f1e244df751bfc41f2f6d15be5152d3"
	paymentsPath = "/api/v1/payments"
)

type paymentResp struct {
	PayID          string `json:"pay_id"`
	DepositAddr    string `json:"deposit_addr"`
	ChainID        int64  `json:"chain_id"`
	Token          string `json:"token"`
	ExpectedAmount string `json:"expected_amount"`
	ExpireAt       string `json:"expire_at"`
	CashierURL     string `json:"cashier_url"`
}

// e2eTokenAddr 从公开 tokens 接口取已登记代币合约地址。
// 建单校验要求 token 必须在 token_meta_tab 登记且 enabled（传符号会被拒），优先 TKA，无则取列表首个。
func e2eTokenAddr(t *testing.T) string {
	t.Helper()
	res, err := http.Get(apiBase + "/api/v1/tokens?chainId=31337")
	if err != nil {
		t.Skipf("api_svr 未启动（%v），跳过网关用例", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("tokens list: HTTP %d", res.StatusCode)
	}
	var resp struct {
		Tokens []struct {
			Symbol    string `json:"symbol"`
			TokenAddr string `json:"token_addr"`
		} `json:"tokens"`
	}
	if err := json.NewDecoder(res.Body).Decode(&resp); err != nil {
		t.Fatalf("tokens decode: %v", err)
	}
	fallback := ""
	for _, tk := range resp.Tokens {
		if tk.TokenAddr == "" {
			continue
		}
		if fallback == "" {
			fallback = tk.TokenAddr
		}
		if tk.Symbol == "TKA" {
			return tk.TokenAddr
		}
	}
	if fallback == "" {
		t.Fatal("无已登记代币（token_meta_tab 为空，先执行 Deploy.s.sol 部署并登记）")
	}
	return fallback
}

// hmacCreatePayment 按网关入站签名规范调用建单接口
func hmacCreatePayment(t *testing.T, orderNo, amount string) paymentResp {
	t.Helper()
	token := e2eTokenAddr(t)
	body := fmt.Sprintf(
		`{"merchant_order_no":%q,"amount":%q,"chain_id":31337,"token":%q}`,
		orderNo, amount, token)
	ts := fmt.Sprintf("%d", time.Now().Unix())
	sts := coinhmac.BuildIncomingStringToSign(ts, "POST", paymentsPath, []byte(body))
	sig := coinhmac.SignString(merchantSec, sts)

	req, err := http.NewRequest(http.MethodPost, apiBase+paymentsPath, bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Merchant-Key", merchantKey)
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Nonce", fmt.Sprintf("e2e-%d-%s", time.Now().UnixNano(), orderNo))
	req.Header.Set("X-Signature", sig)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("api_svr 未启动（%v），跳过网关用例", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create payment: HTTP %d", res.StatusCode)
	}

	raw, _ := io.ReadAll(res.Body)
	// 兼容 {code,data} 包装与裸响应两种形态
	var wrapped struct {
		Code int         `json:"code"`
		Data paymentResp `json:"data"`
	}
	_ = json.Unmarshal(raw, &wrapped)
	if wrapped.Data.PayID != "" {
		return wrapped.Data
	}
	var bare paymentResp
	_ = json.Unmarshal(raw, &bare)
	return bare
}

func kafkaUp() bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:9093", time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func TestCreatePaymentAndIdempotent(t *testing.T) {
	orderNo := fmt.Sprintf("E2E-%d-001", time.Now().UnixNano()%1_000_000_000)

	r1 := hmacCreatePayment(t, orderNo, "1.500000000000000000")
	if r1.PayID == "" {
		t.Fatal("pay_id 为空")
	}
	if !strings.HasPrefix(r1.DepositAddr, "0x") {
		t.Fatalf("deposit_addr 非法: %s", r1.DepositAddr)
	}
	if r1.ExpectedAmount != "1.500000000000000000" {
		t.Fatalf("expected_amount = %s", r1.ExpectedAmount)
	}
	if r1.ExpireAt == "" {
		t.Fatal("expire_at 为空")
	}
	t.Logf("建单成功: pay_id=%s addr=%s expire=%s", r1.PayID, r1.DepositAddr, r1.ExpireAt)

	// 同 merchant_order_no 重复建单 → 幂等返回同一 pay_id（td_v3 §5.13）
	r2 := hmacCreatePayment(t, orderNo, "1.500000000000000000")
	if r2.PayID != r1.PayID {
		t.Fatalf("幂等失败: 第1次 %s, 第2次 %s", r1.PayID, r2.PayID)
	}
	if r2.DepositAddr != r1.DepositAddr {
		t.Fatalf("幂等返回地址不一致: %s vs %s", r1.DepositAddr, r2.DepositAddr)
	}
	t.Logf("幂等通过: 两次均返回 pay_id=%s", r1.PayID)
}

func TestCashierQuery(t *testing.T) {
	orderNo := fmt.Sprintf("E2E-%d-002", time.Now().UnixNano()%1_000_000_000)
	pay := hmacCreatePayment(t, orderNo, "2.000000000000000000")

	res, err := http.Get(apiBase + "/api/v1/cashier/payments/" + pay.PayID)
	if err != nil {
		t.Skipf("api_svr 未启动: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("cashier query: HTTP %d", res.StatusCode)
	}
	var got struct {
		PayID       string `json:"pay_id"`
		Status      string `json:"status"`
		DepositAddr string `json:"deposit_addr"`
	}
	_ = json.NewDecoder(res.Body).Decode(&got)
	if got.PayID != pay.PayID || got.DepositAddr != pay.DepositAddr {
		t.Fatalf("cashier 返回不一致: %+v", got)
	}
	if got.Status != "WAITING_PAYMENT" {
		t.Fatalf("status = %s, want WAITING_PAYMENT", got.Status)
	}
	t.Logf("收银台查询通过: status=%s addr=%s", got.Status, got.DepositAddr)
}

func TestMerchantAppOrderFlow(t *testing.T) {
	res, err := http.Get(merchantApp + "/api/products")
	if err != nil {
		t.Skipf("merchant_app 未启动（npm run dev -p 8089）: %v", err)
	}
	defer res.Body.Close()

	var products []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
		Price string `json:"price"`
	}
	if err := json.NewDecoder(res.Body).Decode(&products); err != nil {
		t.Fatalf("products decode: %v", err)
	}
	if len(products) == 0 {
		t.Fatal("商品列表为空（product_tab 种子数据缺失）")
	}

	body := fmt.Sprintf(`{"productId":%d}`, products[0].ID)
	res2, err := http.Post(merchantApp+"/api/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Skipf("merchant_app 未启动: %v", err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("下单: HTTP %d", res2.StatusCode)
	}
	var order struct {
		OrderNo    string `json:"order_no"`
		PayID      string `json:"pay_id"`
		CashierURL string `json:"cashier_url"`
	}
	if err := json.NewDecoder(res2.Body).Decode(&order); err != nil {
		t.Fatalf("order decode: %v", err)
	}
	if order.OrderNo == "" || order.PayID == "" || order.CashierURL == "" {
		t.Fatalf("下单返回不完整: %+v", order)
	}
	t.Logf("商户下单主流程通过: order_no=%s pay_id=%s cashier=%s",
		order.OrderNo, order.PayID, order.CashierURL)
}

// TestMockCallbackFullFlow 下单 → mock 链上确认（order_svr 延迟 5s）→ Kafka
//
//	→ callback_svr 签名回调 → merchant_app 验签 → 订单 PAID
//
// 依赖：api/order/wallet/callback 四服务 + merchant_app 全部启动
func TestMockCallbackFullFlow(t *testing.T) {
	t.Skip("MockChain 已关闭（2026-12-21 起真扫链驱动）；回调闭环由 full_flow_test.go 真链集成测试覆盖")
	if !kafkaUp() {
		t.Skip("Kafka(127.0.0.1:9093) 未启动：mock 回调链路依赖 Kafka，跳过")
	}
	res, err := http.Get(merchantApp + "/api/products")
	if err != nil {
		t.Skipf("merchant_app 未启动: %v", err)
	}
	var products []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	_ = json.NewDecoder(res.Body).Decode(&products)
	res.Body.Close()
	if len(products) == 0 {
		t.Fatal("商品列表为空")
	}

	body := fmt.Sprintf(`{"productId":%d}`, products[0].ID)
	res2, err := http.Post(merchantApp+"/api/orders", "application/json", strings.NewReader(body))
	if err != nil {
		t.Skipf("merchant_app 未启动: %v", err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("下单: HTTP %d", res2.StatusCode)
	}
	var order struct {
		OrderNo string `json:"order_no"`
		PayID   string `json:"pay_id"`
	}
	if err := json.NewDecoder(res2.Body).Decode(&order); err != nil {
		t.Fatalf("order decode: %v", err)
	}

	// mock 确认延迟 5s + 回调即时：40s 内订单应变 PAID
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		res3, err := http.Get(merchantApp + "/api/orders/" + order.OrderNo)
		if err != nil {
			continue
		}
		var st struct {
			OrderStatus string `json:"order_status"`
			PayStatus   string `json:"pay_status"`
		}
		_ = json.NewDecoder(res3.Body).Decode(&st)
		res3.Body.Close()
		if st.OrderStatus == "PAID" {
			t.Logf("全链路闭环通过: order_no=%s pay_id=%s pay_status=%s", order.OrderNo, order.PayID, st.PayStatus)
			return
		}
	}
	t.Fatal("40s 内订单未变 PAID（检查 order_svr mock / Kafka / callback_svr / merchant_app 验签）")
}
