# Main Flow Sequence: Sweep & Settlement (Ledger Entries → Payout)

Periodic batch sweep (via contract) → SWEEP/GAS ledger entries + address release → merchant balance rolled into settlement batches → cold wallet payout → Settled write-back.

> SVG version: [flow-settlement.en.svg](./flow-settlement.en.svg)

```mermaid
sequenceDiagram
    autonumber
    participant CH as chain_svr
    participant SG as sign_svr
    participant CT as BatchSweep contract
    participant K as Kafka
    participant W as wallet_svr
    participant S as settle_svr

    CH->>CH: sweepRound aggregates addresses to sweep → derive batchId
    CH->>CT: batchFuelNative batch fuel top-up (operator)
    CH->>SG: SignRawTx (approve / batchSweepToken)
    CH->>CT: batchSweepToken (batchId anti-replay)<br/>Multiple deposit addresses → sweep wallet
    CH->>K: cpay.sweep.batch.confirmed
    K->>W: Consume
    W->>W: Book SWEEP_OUT + GAS_COST<br/>Address SWEEPED → cooldown → released FREE
    W->>W: settleBatchRound:<br/>Merchant Pending → Available → batch GENERATED
    W->>K: cpay.settlement.batch
    K->>S: Consume → create payout_task (batch_id unique)
    S->>SG: SignBatch (cold wallet transfer net → merchant payout_addr)
    S->>S: On-chain confirmed → CONFIRMED
    S->>W: RecordSettleOut (Available → Settled, credit Treasury)
```
