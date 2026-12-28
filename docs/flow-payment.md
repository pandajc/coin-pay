# 主流程时序图：支付确认链路（下单 → 回调）

商户 HMAC 建单 → 领取收款地址 → 用户付款 → 扫链确认 → 状态机推进 + 复式记账 → 回调商家。

> SVG 版本：[flow-payment.svg](./flow-payment.svg)

```mermaid
sequenceDiagram
    autonumber
    actor U as 用户
    participant M as merchant_app
    participant A as api_svr
    participant O as order_svr
    participant W as wallet_svr
    participant C as 收银台
    participant CH as chain_svr
    participant K as Kafka
    participant CB as callback_svr
    participant B as 商家后端

    M->>A: POST /api/v1/payments (HMAC 签名)
    A->>O: CreatePayment (幂等建单 WAITING_PAYMENT)
    A->>W: AcquireAddress (CAS 领取 FREE 地址)
    A-->>M: pay_id + 收银台 URL (附 t 凭证)
    U->>C: 打开收银台 (倒计时 + 选币 + 二维码)
    U->>U: 钱包 ERC20 transfer 到收款地址
    CH->>CH: 扫链捕获 Transfer<br/>判定金额/绑定/幂等 (tx_hash 唯一)
    CH->>K: cpay.payment.confirmed
    K->>O: 消费
    O->>O: CAS 状态机 WAITING_PAYMENT → CONFIRMED
    K->>W: 消费
    W->>W: 记账 PAY_IN + FEE_DEDUCT (fee = 实付 × 费率快照)
    K->>CB: 消费
    CB->>B: POST 回调 + HMAC (退避重试 / 熔断 / 死信)
    B-->>CB: 2xx
    C->>A: 轮询支付状态
    C-->>U: 支付成功页
    M->>A: GET /api/v1/payments/{id} 轮询 (可选)
```
