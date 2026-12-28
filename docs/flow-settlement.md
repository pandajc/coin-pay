# 主流程时序图：归集与结算链路（资金落库 → 打款）

定期归集（合约批量）→ 账本记 SWEEP/GAS 分录 + 地址释放 → 商户余额流转生成结算批次 → 冷钱包打款 → Settled 回写。

> SVG 版本：[flow-settlement.svg](./flow-settlement.svg)

```mermaid
sequenceDiagram
    autonumber
    participant CH as chain_svr
    participant SG as sign_svr
    participant CT as BatchSweep 合约
    participant K as Kafka
    participant W as wallet_svr
    participant S as settle_svr

    CH->>CH: sweepRound 聚合待归集地址 → 派生 batchId
    CH->>CT: batchFuelNative 批量加油 (operator)
    CH->>SG: SignRawTx (approve / batchSweepToken)
    CH->>CT: batchSweepToken (batchId 防重放)<br/>多收款地址 → 归集钱包
    CH->>K: cpay.sweep.batch.confirmed
    K->>W: 消费
    W->>W: 记账 SWEEP_OUT + GAS_COST<br/>地址 SWEEPED → 冷却 → 释放 FREE
    W->>W: settleBatchRound:<br/>商户 Pending → Available → 结算批次 GENERATED
    W->>K: cpay.settlement.batch
    K->>S: 消费 → 建 payout_task (batch_id 唯一)
    S->>SG: SignBatch (冷钱包 transfer net → 商户 payout_addr)
    S->>S: 上链确认 → CONFIRMED
    S->>W: RecordSettleOut (Available → Settled, 贷 Treasury)
```
