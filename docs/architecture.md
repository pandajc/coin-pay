# 系统架构图

coin-pay 网关集群与外部系统的整体拓扑：7 个 Go 微服务 + 收银台 + 演示商城，Kafka 作为事件主干，anvil 为本地演示链。

> SVG 版本：[architecture.svg](./architecture.svg)

```mermaid
---
config:
  htmlLabels: false
---
flowchart LR
    subgraph EXT["外部"]
        MALL["merchant_app :8089<br/>演示商城 (Next.js)"]
        USER["用户钱包<br/>(MetaMask)"]
        BIZ["商家后端系统"]
    end

    subgraph SVC["coin-pay 网关集群"]
        API["api_svr :8081<br/>REST 商户网关<br/>HMAC 验签 + admin + 收银台 API"]
        ORDER["order_svr :8082<br/>支付单状态机<br/>过期扫描"]
        WALLET["wallet_svr :8083<br/>地址池 + 复式账本<br/>结算批次生成"]
        SIGN["sign_svr :8084<br/>密钥托管 (LevelDB)<br/>HD 派生 + 签名"]
        CHAIN["chain_svr :8085<br/>扫链判定 + 归集/退款执行<br/>余额快照"]
        CB["callback_svr :8086<br/>回调投递管线<br/>(限流/熔断/退避/死信)"]
        SETTLE["settle_svr :8087<br/>打款 worker + 每日对账"]
        CASH["frontend_svr :8088<br/>收银台 (React+RainbowKit)"]
    end

    subgraph INFRA["基础设施"]
        K[("Kafka<br/>cpay.* 事件")]
        R[("Redis")]
        PG[("PostgreSQL<br/>cpay_db")]
    end

    subgraph ONCHAIN["EVM 链 (anvil :8546)"]
        TOKEN["TokenA (ERC20)"]
        BS["BatchSweep 合约"]
    end

    BIZ -- "HTTP + HMAC" --> API
    MALL -- "代理下单/取消" --> API
    API --> ORDER
    API --> WALLET
    MALL -- "跳转 cashier_url" --> CASH
    CASH -- "轮询支付状态" --> API
    USER -- "ERC20 transfer 付款" --> TOKEN

    CHAIN -- "扫 Transfer 事件" --> TOKEN
    CHAIN -- "fuel/approve/sweep/退款" --> BS
    SETTLE -- "冷钱包打款" --> BS
    CHAIN --> SIGN
    SETTLE --> SIGN
    WALLET --> SIGN

    CHAIN -- "payment.confirmed<br/>sweep.batch.confirmed" --> K
    WALLET -- "settlement.batch 等" --> K
    K --> ORDER
    K --> WALLET
    K --> CB
    K --> SETTLE
    CB -- "POST 回调 + HMAC" --> BIZ
```
