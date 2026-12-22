-- coin-pay 网关库 cpay_db（td_v3.md §5，PostgreSQL 版）
-- 金额一律 NUMERIC(36,18)，时间一律 TIMESTAMPTZ，所有表带 created_at/updated_at

-- 5.1 商家表
CREATE TABLE merchant_tab (
  id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  merchant_code       VARCHAR(64)   NOT NULL,
  name                VARCHAR(128)  NOT NULL DEFAULT '',
  api_key             VARCHAR(128)  NOT NULL,
  api_secret_enc      VARCHAR(512)  NOT NULL DEFAULT '',
  prev_api_secret_enc VARCHAR(512)  NOT NULL DEFAULT '',
  secret_rotated_at   TIMESTAMPTZ,
  callback_url        VARCHAR(512)  NOT NULL DEFAULT '',
  fee_rate            NUMERIC(10,6) NOT NULL DEFAULT 0,
  payout_addr         VARCHAR(42)   NOT NULL DEFAULT '',
  status              SMALLINT      NOT NULL DEFAULT 1,
  risk_level          SMALLINT      NOT NULL DEFAULT 1,
  created_at          TIMESTAMPTZ   NOT NULL DEFAULT now(),
  updated_at          TIMESTAMPTZ   NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_merchant_code ON merchant_tab (merchant_code);
CREATE UNIQUE INDEX uk_merchant_api_key ON merchant_tab (api_key);

-- 5.2 支付单表
CREATE TABLE payments_tab (
  pay_id            VARCHAR(64)    PRIMARY KEY,
  merchant_id       BIGINT         NOT NULL,
  merchant_order_no VARCHAR(128)   NOT NULL DEFAULT '',
  idem_key          VARCHAR(64)    NOT NULL,
  chain_id          BIGINT         NOT NULL DEFAULT 0,
  token_addr        VARCHAR(42)    NOT NULL DEFAULT '',
  expected_amount   NUMERIC(36,18) NOT NULL DEFAULT 0,
  paid_amount       NUMERIC(36,18) NOT NULL DEFAULT 0,
  deposit_addr      VARCHAR(42)    NOT NULL DEFAULT '',
  address_id        BIGINT         NOT NULL DEFAULT 0,
  status            VARCHAR(20)    NOT NULL DEFAULT 'CREATED',
  late_flag         SMALLINT       NOT NULL DEFAULT 0,
  tx_hash           VARCHAR(128),
  confirmations     INT            NOT NULL DEFAULT 0,
  overpaid_flag     SMALLINT       NOT NULL DEFAULT 0,
  expire_at         TIMESTAMPTZ,
  closed_at         TIMESTAMPTZ,
  confirmed_at      TIMESTAMPTZ,
  created_at        TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_payments_idem_key ON payments_tab (idem_key);
CREATE UNIQUE INDEX uk_payments_tx_hash ON payments_tab (tx_hash);
CREATE INDEX idx_payments_status_expire ON payments_tab (status, expire_at);
CREATE INDEX idx_payments_deposit_addr ON payments_tab (deposit_addr);

-- 5.3 父地址表（方案 B：sign_svr 持助记词做全部派生；本表只存地址与序号，无任何密钥材料）
CREATE TABLE addr_parent_tab (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  chain_id    BIGINT      NOT NULL,
  parent_addr VARCHAR(42) NOT NULL,
  seq         BIGINT      NOT NULL DEFAULT 0,  -- BIP44 地址索引 m/44'/60'/0'/0/{seq}（单调递增）
  batch_no    VARCHAR(64) NOT NULL DEFAULT '',
  status      SMALLINT    NOT NULL DEFAULT 1, -- 1=ACTIVE 0=RETIRED(多种子轮换预留)
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_addr_parent_addr ON addr_parent_tab (parent_addr);
CREATE INDEX idx_addr_parent_chain ON addr_parent_tab (chain_id, status);

-- 5.x 归集链上交易表（多 EOA → 一合约出口，多对一；batch_id 与合约 executedBatches 同源防重）
CREATE TABLE sweep_tx_tab (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  chain_id     BIGINT         NOT NULL,
  batch_id     VARCHAR(80)    NOT NULL,
  token_addr   VARCHAR(42)    NOT NULL,
  from_addrs   TEXT           NOT NULL,
  to_addr      VARCHAR(42)    NOT NULL,
  total_amount NUMERIC(36,18) NOT NULL DEFAULT 0,
  tx_hash      VARCHAR(128)   NOT NULL DEFAULT '',
  block_number BIGINT         NOT NULL DEFAULT 0,
  gas_cost     NUMERIC(36,18) NOT NULL DEFAULT 0,
  status       VARCHAR(16)    NOT NULL DEFAULT 'PENDING', -- PENDING/SUBMITTED/CONFIRMED/FAILED
  created_at   TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_sweep_tx_batch ON sweep_tx_tab (batch_id);

-- 5.x 扫链检查点（chain_svr 按链记住扫描位置）
CREATE TABLE chain_checkpoint_tab (
  chain_id   BIGINT PRIMARY KEY,
  last_block BIGINT      NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 5.3 派生地址池（子地址：parent_addr 建立父子映射，签名时按此反查父地址再调 sign_svr）
CREATE TABLE address_pool_tab (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  chain_id        BIGINT         NOT NULL,
  parent_addr     VARCHAR(42)    NOT NULL DEFAULT '', -- 父地址（空=历史种子地址）
  derive_index    BIGINT         NOT NULL,            -- 父地址内的派生序号
  addr            VARCHAR(42)    NOT NULL,
  batch_no        VARCHAR(64)    NOT NULL DEFAULT '',
  status          SMALLINT       NOT NULL DEFAULT 0, -- 0=SEEDING 1=FREE 2=BOUND 3=SWEEPING 4=SWEEPED
  bound_pay_id    VARCHAR(64)    NOT NULL DEFAULT '',
  balance         NUMERIC(36,18) NOT NULL DEFAULT 0,
  native_balance  NUMERIC(36,18) NOT NULL DEFAULT 0,
  reuse_ready_at  TIMESTAMPTZ,
  last_balance_at TIMESTAMPTZ,
  created_at      TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_addr_pool_addr ON address_pool_tab (addr);
CREATE UNIQUE INDEX uk_addr_pool_parent_index ON address_pool_tab (chain_id, parent_addr, derive_index);
CREATE INDEX idx_addr_pool_status ON address_pool_tab (status, chain_id);
CREATE INDEX idx_addr_pool_batch ON address_pool_tab (batch_no, status);
CREATE INDEX idx_addr_pool_reuse ON address_pool_tab (status, reuse_ready_at);
CREATE INDEX idx_addr_pool_parent ON address_pool_tab (parent_addr);

-- 5.4 链上交易表
CREATE TABLE tx_receipt_tab (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  chain_id        BIGINT         NOT NULL DEFAULT 0,
  tx_hash         VARCHAR(128)   NOT NULL,
  log_index       INT            NOT NULL DEFAULT 0,
  block_number    BIGINT         NOT NULL DEFAULT 0,
  block_hash      VARCHAR(66)    NOT NULL DEFAULT '',
  tx_index        INT            NOT NULL DEFAULT 0,
  from_addr       VARCHAR(42)    NOT NULL DEFAULT '',
  to_addr         VARCHAR(42)    NOT NULL DEFAULT '',
  token_addr      VARCHAR(42)    NOT NULL DEFAULT '',
  amount          NUMERIC(36,18) NOT NULL DEFAULT 0,
  status          VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
  review_flag     SMALLINT       NOT NULL DEFAULT 0, -- 1=待处理异常资金 0=仅记录备案
  mismatch_reason VARCHAR(32)    NOT NULL DEFAULT '',
  confirmations   INT            NOT NULL DEFAULT 0,
  processed       SMALLINT       NOT NULL DEFAULT 0,
  bound_pay_id    VARCHAR(64)    NOT NULL DEFAULT '',
  created_at      TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ    NOT NULL DEFAULT now()
);
-- 用户支付交易一对一：tx_hash 单字段唯一
CREATE UNIQUE INDEX uk_tx_receipt_hash ON tx_receipt_tab (tx_hash);
CREATE INDEX idx_tx_receipt_to_block ON tx_receipt_tab (to_addr, block_number);
CREATE INDEX idx_tx_receipt_review ON tx_receipt_tab (review_flag, status);

-- 5.5 回调日志表
CREATE TABLE callback_log_tab (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  callback_no   VARCHAR(96)  NOT NULL,
  pay_id        VARCHAR(64)  NOT NULL,
  merchant_id   BIGINT       NOT NULL,
  event_type    VARCHAR(32)  NOT NULL DEFAULT '',
  payload       TEXT         NOT NULL DEFAULT '',
  target_url    VARCHAR(512) NOT NULL DEFAULT '',
  status        VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
  attempt_count INT          NOT NULL DEFAULT 0,
  next_retry_at TIMESTAMPTZ,
  last_http_code INT         NOT NULL DEFAULT 0,
  last_error    VARCHAR(512) NOT NULL DEFAULT '',
  delivered_at  TIMESTAMPTZ,
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_callback_no ON callback_log_tab (callback_no);
CREATE INDEX idx_callback_m_status_retry ON callback_log_tab (merchant_id, status, next_retry_at);
CREATE INDEX idx_callback_pay_event ON callback_log_tab (pay_id, event_type);

-- 5.6 加油任务表
CREATE TABLE fuel_task_tab (
  id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  fuel_no        VARCHAR(64)    NOT NULL,
  chain_id       BIGINT         NOT NULL DEFAULT 0,
  operator_addr  VARCHAR(42)    NOT NULL DEFAULT '',
  to_addr        VARCHAR(42)    NOT NULL DEFAULT '',
  amount         NUMERIC(36,18) NOT NULL DEFAULT 0,
  status         VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
  tx_hash        VARCHAR(128)   NOT NULL DEFAULT '',
  gas_price      NUMERIC(36,18) NOT NULL DEFAULT 0,
  nonce          BIGINT         NOT NULL DEFAULT 0,
  sweep_task_id  BIGINT         NOT NULL DEFAULT 0,
  created_at     TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at     TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_fuel_no ON fuel_task_tab (fuel_no);
CREATE INDEX idx_fuel_status ON fuel_task_tab (status, created_at);
CREATE INDEX idx_fuel_sweep ON fuel_task_tab (sweep_task_id);

-- 5.7 归集任务表（段1：热钱包→归集钱包）
CREATE TABLE sweep_task_tab (
  id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  task_no         VARCHAR(64)    NOT NULL,
  chain_id        BIGINT         NOT NULL DEFAULT 0,
  token_addr      VARCHAR(42)    NOT NULL DEFAULT '',
  address_id      BIGINT         NOT NULL DEFAULT 0,
  deposit_addr    VARCHAR(42)    NOT NULL DEFAULT '',
  amount          NUMERIC(36,18) NOT NULL DEFAULT 0,
  to_addr         VARCHAR(42)    NOT NULL DEFAULT '', -- 归集目标=归集钱包
  mode            SMALLINT       NOT NULL DEFAULT 1,  -- 1=单地址直转 2=合约批量
  status          VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
  fuel_task_id    BIGINT         NOT NULL DEFAULT 0,
  tx_hash         VARCHAR(128)   NOT NULL DEFAULT '',
  gas_cost_native NUMERIC(36,18) NOT NULL DEFAULT 0,
  retry_count     INT            NOT NULL DEFAULT 0,
  executed_at     TIMESTAMPTZ,
  created_at      TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_sweep_task_no ON sweep_task_tab (task_no);
CREATE INDEX idx_sweep_status ON sweep_task_tab (status, created_at);

-- 5.7.1 入库任务表（段2：归集钱包→冷钱包）
CREATE TABLE vault_task_tab (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  vault_no    VARCHAR(64)    NOT NULL,
  chain_id    BIGINT         NOT NULL DEFAULT 0,
  from_addr   VARCHAR(42)    NOT NULL DEFAULT '',
  to_addr     VARCHAR(42)    NOT NULL DEFAULT '', -- 冷钱包
  amount      NUMERIC(36,18) NOT NULL DEFAULT 0,
  status      VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
  tx_hash     VARCHAR(128)   NOT NULL DEFAULT '',
  gas_price   NUMERIC(36,18) NOT NULL DEFAULT 0,
  nonce       BIGINT         NOT NULL DEFAULT 0,
  retry_count INT            NOT NULL DEFAULT 0,
  executed_at TIMESTAMPTZ,
  created_at  TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_vault_no ON vault_task_tab (vault_no);
CREATE INDEX idx_vault_status ON vault_task_tab (status, created_at);

-- 5.8 账户表
CREATE TABLE ledger_account_tab (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  account_type      SMALLINT       NOT NULL, -- 1=MERCHANT 2=TREASURY 3=FEE_INCOME 4=EXPENSE_GAS 5=AGGREGATE 6=DEPOSIT_TRANSIT 7=GAS_STATION
  merchant_id       BIGINT         NOT NULL DEFAULT 0,
  currency          VARCHAR(16)    NOT NULL DEFAULT '',
  pending_balance   NUMERIC(36,18) NOT NULL DEFAULT 0,
  available_balance NUMERIC(36,18) NOT NULL DEFAULT 0,
  settled_balance   NUMERIC(36,18) NOT NULL DEFAULT 0,
  version           INT            NOT NULL DEFAULT 0,
  created_at        TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_ledger_account ON ledger_account_tab (merchant_id, account_type, currency);

-- 5.9 账本流水表
CREATE TABLE ledger_entry_tab (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  entry_no      VARCHAR(160)   NOT NULL, -- SWEEP:{batch76}:{pay_id}≈103（payID 粒度，2026-12-22）
  account_id    BIGINT         NOT NULL,
  merchant_id   BIGINT         NOT NULL DEFAULT 0,
  direction     SMALLINT       NOT NULL, -- 1=DEBIT 2=CREDIT
  amount        NUMERIC(36,18) NOT NULL DEFAULT 0,
  balance_after NUMERIC(36,18) NOT NULL DEFAULT 0,
  entry_type    VARCHAR(24)    NOT NULL DEFAULT '',
  ref_type      VARCHAR(16)    NOT NULL DEFAULT '',
  ref_id        VARCHAR(96)    NOT NULL DEFAULT '',
  memo          VARCHAR(256)   NOT NULL DEFAULT '',
  occurred_at   TIMESTAMPTZ    NOT NULL DEFAULT now(),
  created_at    TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ    NOT NULL DEFAULT now()
);
-- 复式记账同号两腿（借/贷各自唯一，保留业务幂等语义）
CREATE UNIQUE INDEX uk_entry_no_dir ON ledger_entry_tab (entry_no, direction);
CREATE INDEX idx_entry_acct_time ON ledger_entry_tab (account_id, occurred_at);
CREATE INDEX idx_entry_ref ON ledger_entry_tab (ref_type, ref_id);

-- 5.10 结算批次表（全自动，无审批态）
CREATE TABLE settlement_batch_tab (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  batch_no     VARCHAR(64)    NOT NULL,
  merchant_id  BIGINT         NOT NULL,
  token_addr   VARCHAR(42)    NOT NULL DEFAULT '',
  total_amount NUMERIC(36,18) NOT NULL DEFAULT 0,
  fee_amount   NUMERIC(36,18) NOT NULL DEFAULT 0,
  gas_cost     NUMERIC(36,18) NOT NULL DEFAULT 0, -- 平台侧信息列，不扣商户
  net_amount   NUMERIC(36,18) NOT NULL DEFAULT 0,
  status       VARCHAR(16)    NOT NULL DEFAULT 'GENERATED',
  executed_at  TIMESTAMPTZ,
  created_at   TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_batch_no ON settlement_batch_tab (batch_no);
CREATE INDEX idx_batch_status ON settlement_batch_tab (status, created_at);
CREATE INDEX idx_batch_merchant ON settlement_batch_tab (merchant_id, created_at);

-- 5.11 打款任务表
CREATE TABLE payout_task_tab (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  batch_id    BIGINT         NOT NULL,
  merchant_id BIGINT         NOT NULL,
  chain_id    BIGINT         NOT NULL DEFAULT 0,
  token_addr  VARCHAR(42)    NOT NULL DEFAULT '',
  to_addr     VARCHAR(42)    NOT NULL DEFAULT '',
  amount      NUMERIC(36,18) NOT NULL DEFAULT 0,
  status      VARCHAR(16)    NOT NULL DEFAULT 'PENDING',
  tx_hash     VARCHAR(128)   NOT NULL DEFAULT '',
  nonce       BIGINT         NOT NULL DEFAULT 0,
  gas_price   NUMERIC(36,18) NOT NULL DEFAULT 0,
  retry_count INT            NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at  TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_payout_batch ON payout_task_tab (batch_id);
CREATE INDEX idx_payout_status ON payout_task_tab (status);

-- 5.x 支付代币元数据（收银台 token 列表接口；建单校验合法 token）
CREATE TABLE token_meta_tab (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  chain_id   BIGINT      NOT NULL,
  symbol     VARCHAR(16) NOT NULL,
  name       VARCHAR(64) NOT NULL,
  token_addr VARCHAR(42) NOT NULL,
  decimals   INT         NOT NULL DEFAULT 18,
  enabled    SMALLINT    NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_token_meta_addr ON token_meta_tab (token_addr);
CREATE INDEX idx_token_meta_chain ON token_meta_tab (chain_id, enabled);
