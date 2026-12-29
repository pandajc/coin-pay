# Main Flow Sequence: Payment Confirmation (Create Order → Callback)

Merchant creates order via HMAC → claim a deposit address → user pays → chain-scan confirmation → state machine advance + double-entry ledger → callback to the merchant.

> SVG version: [flow-payment.en.svg](./flow-payment.en.svg)

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant M as merchant_app
    participant A as api_svr
    participant O as order_svr
    participant W as wallet_svr
    participant C as Cashier
    participant CH as chain_svr
    participant K as Kafka
    participant CB as callback_svr
    participant B as Merchant backend

    M->>A: POST /api/v1/payments (HMAC signed)
    A->>O: CreatePayment (idempotent order, WAITING_PAYMENT)
    A->>W: AcquireAddress (claim FREE address via CAS)
    A-->>M: pay_id + cashier URL (with t token)
    U->>C: Open cashier (countdown + asset selection + QR code)
    U->>U: Wallet transfer to deposit address
    CH->>CH: Scan chain, capture Transfer<br/>Validate amount/binding/idempotency (tx_hash unique)
    CH->>K: cpay.payment.confirmed
    K->>O: Consume
    O->>O: CAS state machine WAITING_PAYMENT → CONFIRMED
    K->>W: Consume
    W->>W: Book PAY_IN + FEE_DEDUCT (fee = paid amount × rate snapshot)
    K->>CB: Consume
    CB->>B: POST callback + HMAC (backoff retry / circuit breaker / dead letter)
    B-->>CB: 2xx
    C->>A: Poll payment status
    C-->>U: Payment success page
    M->>A: GET /api/v1/payments/{id} polling (optional)
```
