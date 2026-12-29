# System Architecture

Overall topology of the coin-pay gateway cluster and external systems: 7 Go microservices + cashier + demo mall, with Kafka as the event backbone and anvil as the local demo chain.

> SVG version: [architecture.en.svg](./architecture.en.svg)

```mermaid
---
config:
  htmlLabels: false
---
flowchart LR
    subgraph EXT["External"]
        MALL["merchant_app :8089<br/>Demo mall (Next.js)"]
        USER["User wallet<br/>(MetaMask)"]
        BIZ["Merchant backend"]
    end

    subgraph SVC["coin-pay gateway cluster"]
        API["api_svr :8081<br/>REST merchant gateway<br/>HMAC verify + admin + cashier API"]
        ORDER["order_svr :8082<br/>Payment state machine<br/>Expiry scanner"]
        WALLET["wallet_svr :8083<br/>Address pool + double-entry ledger<br/>Settlement batch generation"]
        SIGN["sign_svr :8084<br/>Key custody (LevelDB)<br/>HD derivation + signing"]
        CHAIN["chain_svr :8085<br/>Chain scan + sweep/refund executor<br/>Balance snapshot"]
        CB["callback_svr :8086<br/>Callback delivery pipeline<br/>(rate limit / circuit breaker / backoff / dead letter)"]
        SETTLE["settle_svr :8087<br/>Payout worker + daily reconciliation"]
        CASH["frontend_svr :8088<br/>Cashier (React+RainbowKit)"]
    end

    subgraph INFRA["Infrastructure"]
        K[("Kafka<br/>cpay.* events")]
        R[("Redis")]
        PG[("PostgreSQL<br/>cpay_db")]
    end

    subgraph ONCHAIN["EVM chain (anvil :8546)"]
        TOKEN["TokenA"]
        BS["BatchSweep contract"]
    end

    BIZ -- "HTTP + HMAC" --> API
    MALL -- "Proxy create/cancel order" --> API
    API --> ORDER
    API --> WALLET
    MALL -- "Redirect to cashier_url" --> CASH
    CASH -- "Poll payment status" --> API
    USER -- "On-chain transfer" --> TOKEN

    CHAIN -- "Scan Transfer events" --> TOKEN
    CHAIN -- "fuel/approve/sweep/refund" --> BS
    SETTLE -- "Cold wallet payout" --> BS
    CHAIN --> SIGN
    SETTLE --> SIGN
    WALLET --> SIGN

    CHAIN -- "payment.confirmed<br/>sweep.batch.confirmed" --> K
    WALLET -- "settlement.batch etc." --> K
    K --> ORDER
    K --> WALLET
    K --> CB
    K --> SETTLE
    CB -- "POST callback + HMAC" --> BIZ
```
