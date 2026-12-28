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

COMMENT ON TABLE merchant_tab IS '商家表：接入平台的商户主档（API 凭证/回调配置/费率/结算地址）';
COMMENT ON COLUMN merchant_tab.id IS '商家 ID（自增主键）';
COMMENT ON COLUMN merchant_tab.merchant_code IS '商家编码（业务唯一标识）';
COMMENT ON COLUMN merchant_tab.name IS '商家名称';
COMMENT ON COLUMN merchant_tab.api_key IS '商家 API Key（公开标识，随 HMAC 请求头携带）';
COMMENT ON COLUMN merchant_tab.api_secret_enc IS '当前 API Secret 密文（服务端加密存储，明文只在签发时展示一次）';
COMMENT ON COLUMN merchant_tab.prev_api_secret_enc IS '轮换前的旧 Secret 密文（宽限期内双秘钥并行验签）';
COMMENT ON COLUMN merchant_tab.secret_rotated_at IS '最近一次 Secret 轮换时间';
COMMENT ON COLUMN merchant_tab.callback_url IS '商家接收回调通知的 URL';
COMMENT ON COLUMN merchant_tab.fee_rate IS '手续费费率（小数，0.006=0.6%）';
COMMENT ON COLUMN merchant_tab.payout_addr IS '结算收款地址（settle_svr 打款目标）';
COMMENT ON COLUMN merchant_tab.status IS '商家状态：1=启用 0=禁用';
COMMENT ON COLUMN merchant_tab.risk_level IS '风险等级：1=低 2=中 3=高';
COMMENT ON COLUMN merchant_tab.created_at IS '创建时间';
COMMENT ON COLUMN merchant_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE payments_tab IS '支付单表：商家建单→分配收款地址→扫链确认→回调的核心单据';
COMMENT ON COLUMN payments_tab.pay_id IS '支付单号（平台主键）';
COMMENT ON COLUMN payments_tab.merchant_id IS '商家 ID（merchant_tab.id）';
COMMENT ON COLUMN payments_tab.merchant_order_no IS '商家订单号（透传，回调原样带回）';
COMMENT ON COLUMN payments_tab.idem_key IS '商家幂等键（同商家防重复建单，唯一）';
COMMENT ON COLUMN payments_tab.chain_id IS '目标链 ID（EIP-155 chainId）';
COMMENT ON COLUMN payments_tab.token_addr IS '收款代币合约地址';
COMMENT ON COLUMN payments_tab.expected_amount IS '应付金额（token 最小精度）';
COMMENT ON COLUMN payments_tab.paid_amount IS '实付金额（扫链确认后回填）';
COMMENT ON COLUMN payments_tab.deposit_addr IS '分配的收款地址（address_pool_tab.addr）';
COMMENT ON COLUMN payments_tab.address_id IS '收款地址 ID（address_pool_tab.id）';
COMMENT ON COLUMN payments_tab.status IS '支付单状态：CREATED/WAITING_PAYMENT/CONFIRMED/EXPIRED/CLOSED/CANCELED';
COMMENT ON COLUMN payments_tab.late_flag IS '晚付标记：1=支付单过期后才到账（走退款流程）';
COMMENT ON COLUMN payments_tab.tx_hash IS '命中的支付交易哈希';
COMMENT ON COLUMN payments_tab.confirmations IS '链上确认数';
COMMENT ON COLUMN payments_tab.overpaid_flag IS '多付标记：1=实付金额>应付金额';
COMMENT ON COLUMN payments_tab.expire_at IS '支付单过期时间';
COMMENT ON COLUMN payments_tab.closed_at IS '关闭时间（过期/取消/关闭时回填）';
COMMENT ON COLUMN payments_tab.confirmed_at IS '支付确认时间';
COMMENT ON COLUMN payments_tab.created_at IS '创建时间';
COMMENT ON COLUMN payments_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE addr_parent_tab IS '父地址表（方案 B：sign_svr 持助记词做全部派生，本表只存地址与序号，无任何密钥材料）';
COMMENT ON COLUMN addr_parent_tab.id IS '主键';
COMMENT ON COLUMN addr_parent_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN addr_parent_tab.parent_addr IS '父地址（BIP44 account 层派生地址，唯一）';
COMMENT ON COLUMN addr_parent_tab.seq IS 'BIP44 地址索引 m/44''/60''/0''/0/{seq}（父地址内单调递增）';
COMMENT ON COLUMN addr_parent_tab.batch_no IS '生成批次号（多种子轮换追踪用）';
COMMENT ON COLUMN addr_parent_tab.status IS '状态：1=ACTIVE 0=RETIRED（多种子轮换预留）';
COMMENT ON COLUMN addr_parent_tab.created_at IS '创建时间';
COMMENT ON COLUMN addr_parent_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE sweep_tx_tab IS '归集链上交易表（多 EOA→一合约出口，多对一；batch_id 与合约 executedBatches 同源防重）';
COMMENT ON COLUMN sweep_tx_tab.id IS '主键';
COMMENT ON COLUMN sweep_tx_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN sweep_tx_tab.batch_id IS '归集批次号（唯一，与合约 executedBatches 同源防重）';
COMMENT ON COLUMN sweep_tx_tab.token_addr IS '归集代币合约地址';
COMMENT ON COLUMN sweep_tx_tab.from_addrs IS '参与归集的源地址列表（JSON 数组）';
COMMENT ON COLUMN sweep_tx_tab.to_addr IS '归集出口地址（归集钱包）';
COMMENT ON COLUMN sweep_tx_tab.total_amount IS '本批归集总金额';
COMMENT ON COLUMN sweep_tx_tab.tx_hash IS '归集交易哈希';
COMMENT ON COLUMN sweep_tx_tab.block_number IS '归集交易所在区块号';
COMMENT ON COLUMN sweep_tx_tab.gas_cost IS '归集 gas 消耗（native 币计）';
COMMENT ON COLUMN sweep_tx_tab.status IS '状态：PENDING/SUBMITTED/CONFIRMED/FAILED';
COMMENT ON COLUMN sweep_tx_tab.created_at IS '创建时间';
COMMENT ON COLUMN sweep_tx_tab.updated_at IS '更新时间';

-- 5.x 扫链检查点（chain_svr 按链记住扫描位置）
CREATE TABLE chain_checkpoint_tab (
  chain_id   BIGINT PRIMARY KEY,
  last_block BIGINT      NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE chain_checkpoint_tab IS '扫链检查点：chain_svr 按链记住扫描位置（每链一行）';
COMMENT ON COLUMN chain_checkpoint_tab.chain_id IS '链 ID（EIP-155 chainId，主键）';
COMMENT ON COLUMN chain_checkpoint_tab.last_block IS '已扫描到的最新区块号';
COMMENT ON COLUMN chain_checkpoint_tab.updated_at IS '检查点更新时间';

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

COMMENT ON TABLE address_pool_tab IS '派生地址池：子地址收款池，parent_addr 建立父子映射，签名时按此反查父地址再调 sign_svr';
COMMENT ON COLUMN address_pool_tab.id IS '地址 ID（payments_tab.address_id 引用）';
COMMENT ON COLUMN address_pool_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN address_pool_tab.parent_addr IS '父地址（空=历史种子地址）';
COMMENT ON COLUMN address_pool_tab.derive_index IS '父地址内的派生序号';
COMMENT ON COLUMN address_pool_tab.addr IS '收款地址（全局唯一）';
COMMENT ON COLUMN address_pool_tab.batch_no IS '生成批次号';
COMMENT ON COLUMN address_pool_tab.status IS '状态：0=SEEDING 1=FREE 2=BOUND 3=SWEEPING 4=SWEEPED';
COMMENT ON COLUMN address_pool_tab.bound_pay_id IS '绑定的支付单号（status=BOUND 时有效）';
COMMENT ON COLUMN address_pool_tab.balance IS '代币余额（扫链缓存）';
COMMENT ON COLUMN address_pool_tab.native_balance IS '原生币余额（判断是否需要加油）';
COMMENT ON COLUMN address_pool_tab.reuse_ready_at IS '可复用时间（确认数达标/释放后可再次分配）';
COMMENT ON COLUMN address_pool_tab.last_balance_at IS '最近余额查询时间';
COMMENT ON COLUMN address_pool_tab.created_at IS '创建时间';
COMMENT ON COLUMN address_pool_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE tx_receipt_tab IS '链上交易回执表：扫链命中的转账流水（用户支付交易一对一，tx_hash 唯一）';
COMMENT ON COLUMN tx_receipt_tab.id IS '主键';
COMMENT ON COLUMN tx_receipt_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN tx_receipt_tab.tx_hash IS '交易哈希（用户支付交易一对一唯一）';
COMMENT ON COLUMN tx_receipt_tab.log_index IS '事件日志序号';
COMMENT ON COLUMN tx_receipt_tab.block_number IS '交易所在区块号';
COMMENT ON COLUMN tx_receipt_tab.block_hash IS '区块哈希';
COMMENT ON COLUMN tx_receipt_tab.tx_index IS '区块内交易序号';
COMMENT ON COLUMN tx_receipt_tab.from_addr IS '付款方地址';
COMMENT ON COLUMN tx_receipt_tab.to_addr IS '收款方地址（我们的收款地址）';
COMMENT ON COLUMN tx_receipt_tab.token_addr IS '代币合约地址（native 转账记零地址）';
COMMENT ON COLUMN tx_receipt_tab.amount IS '转账金额（token 最小精度）';
COMMENT ON COLUMN tx_receipt_tab.status IS '状态：PENDING/CONFIRMED/MISMATCH';
COMMENT ON COLUMN tx_receipt_tab.review_flag IS '1=待处理异常资金 0=仅记录备案';
COMMENT ON COLUMN tx_receipt_tab.mismatch_reason IS '异常原因：AMOUNT_UNDER/DOUBLE_PAY/ORDER_CLOSED/ADDR_RELEASED';
COMMENT ON COLUMN tx_receipt_tab.confirmations IS '链上确认数';
COMMENT ON COLUMN tx_receipt_tab.processed IS '业务处理标记：1=已匹配/入账 0=未处理';
COMMENT ON COLUMN tx_receipt_tab.bound_pay_id IS '匹配到的支付单号';
COMMENT ON COLUMN tx_receipt_tab.created_at IS '创建时间';
COMMENT ON COLUMN tx_receipt_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE callback_log_tab IS '回调日志表：对商家的 webhook 投递记录（票模型，带重试/限流/熔断）';
COMMENT ON COLUMN callback_log_tab.id IS '主键';
COMMENT ON COLUMN callback_log_tab.callback_no IS '回调流水号（唯一）';
COMMENT ON COLUMN callback_log_tab.pay_id IS '支付单号（payments_tab.pay_id）';
COMMENT ON COLUMN callback_log_tab.merchant_id IS '商家 ID（merchant_tab.id）';
COMMENT ON COLUMN callback_log_tab.event_type IS '事件类型：payment.confirmed/wallet.address.created/sweep.batch.confirmed/settlement.batch';
COMMENT ON COLUMN callback_log_tab.payload IS '回调报文（JSON）';
COMMENT ON COLUMN callback_log_tab.target_url IS '投递目标 URL（商家 callback_url）';
COMMENT ON COLUMN callback_log_tab.status IS '状态：PENDING/DELIVERING/SUCCESS/FAILED/DEAD';
COMMENT ON COLUMN callback_log_tab.attempt_count IS '已投递次数';
COMMENT ON COLUMN callback_log_tab.next_retry_at IS '下次重试时间（退避调度）';
COMMENT ON COLUMN callback_log_tab.last_http_code IS '最近一次投递的 HTTP 状态码';
COMMENT ON COLUMN callback_log_tab.last_error IS '最近一次投递错误信息';
COMMENT ON COLUMN callback_log_tab.delivered_at IS '投递成功时间';
COMMENT ON COLUMN callback_log_tab.created_at IS '创建时间';
COMMENT ON COLUMN callback_log_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE fuel_task_tab IS '加油任务表：给待归集地址补 native gas（归集前置步骤）';
COMMENT ON COLUMN fuel_task_tab.id IS '主键';
COMMENT ON COLUMN fuel_task_tab.fuel_no IS '加油单号（唯一）';
COMMENT ON COLUMN fuel_task_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN fuel_task_tab.operator_addr IS 'gas 出资钱包地址（operator）';
COMMENT ON COLUMN fuel_task_tab.to_addr IS '被加油的收款地址';
COMMENT ON COLUMN fuel_task_tab.amount IS '加油金额（native 币）';
COMMENT ON COLUMN fuel_task_tab.status IS '任务状态：PENDING/CONFIRMED/FAILED/CANCELED（通用任务状态机）';
COMMENT ON COLUMN fuel_task_tab.tx_hash IS '加油交易哈希';
COMMENT ON COLUMN fuel_task_tab.gas_price IS '加油交易 gas 单价';
COMMENT ON COLUMN fuel_task_tab.nonce IS '加油交易 nonce';
COMMENT ON COLUMN fuel_task_tab.sweep_task_id IS '关联的归集任务 ID（sweep_task_tab.id）';
COMMENT ON COLUMN fuel_task_tab.created_at IS '创建时间';
COMMENT ON COLUMN fuel_task_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE sweep_task_tab IS '归集任务表（段1：热钱包收款地址→归集钱包）';
COMMENT ON COLUMN sweep_task_tab.id IS '主键';
COMMENT ON COLUMN sweep_task_tab.task_no IS '归集任务号（唯一）';
COMMENT ON COLUMN sweep_task_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN sweep_task_tab.token_addr IS '归集代币合约地址';
COMMENT ON COLUMN sweep_task_tab.address_id IS '源地址 ID（address_pool_tab.id）';
COMMENT ON COLUMN sweep_task_tab.deposit_addr IS '源地址（收款地址）';
COMMENT ON COLUMN sweep_task_tab.amount IS '归集金额';
COMMENT ON COLUMN sweep_task_tab.to_addr IS '归集目标=归集钱包';
COMMENT ON COLUMN sweep_task_tab.mode IS '归集方式：1=单地址直转 2=合约批量';
COMMENT ON COLUMN sweep_task_tab.status IS '任务状态：PENDING/FUELING/SWEEPING/CONFIRMED/FAILED/CANCELED（通用任务状态机）';
COMMENT ON COLUMN sweep_task_tab.fuel_task_id IS '关联加油任务 ID（fuel_task_tab.id）';
COMMENT ON COLUMN sweep_task_tab.tx_hash IS '归集交易哈希';
COMMENT ON COLUMN sweep_task_tab.gas_cost_native IS 'gas 消耗（native 币计）';
COMMENT ON COLUMN sweep_task_tab.retry_count IS '重试次数';
COMMENT ON COLUMN sweep_task_tab.executed_at IS '上链执行时间';
COMMENT ON COLUMN sweep_task_tab.created_at IS '创建时间';
COMMENT ON COLUMN sweep_task_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE vault_task_tab IS '入库任务表（段2：归集钱包→冷钱包）';
COMMENT ON COLUMN vault_task_tab.id IS '主键';
COMMENT ON COLUMN vault_task_tab.vault_no IS '入库任务号（唯一）';
COMMENT ON COLUMN vault_task_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN vault_task_tab.from_addr IS '出金地址（归集钱包）';
COMMENT ON COLUMN vault_task_tab.to_addr IS '入库目标=冷钱包';
COMMENT ON COLUMN vault_task_tab.amount IS '入库金额';
COMMENT ON COLUMN vault_task_tab.status IS '状态：PENDING/CONFIRMED/FAILED';
COMMENT ON COLUMN vault_task_tab.tx_hash IS '入库交易哈希';
COMMENT ON COLUMN vault_task_tab.gas_price IS '入库交易 gas 单价';
COMMENT ON COLUMN vault_task_tab.nonce IS '入库交易 nonce';
COMMENT ON COLUMN vault_task_tab.retry_count IS '重试次数';
COMMENT ON COLUMN vault_task_tab.executed_at IS '上链执行时间';
COMMENT ON COLUMN vault_task_tab.created_at IS '创建时间';
COMMENT ON COLUMN vault_task_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE ledger_account_tab IS '账户表：复式记账账户余额（按 商户×账户类型×币种 唯一）';
COMMENT ON COLUMN ledger_account_tab.id IS '账户 ID（账本流水 account_id 引用）';
COMMENT ON COLUMN ledger_account_tab.account_type IS '账户类型：1=MERCHANT 2=TREASURY 3=FEE_INCOME 4=EXPENSE_GAS 5=AGGREGATE 6=DEPOSIT_TRANSIT 7=GAS_STATION';
COMMENT ON COLUMN ledger_account_tab.merchant_id IS '商家 ID（平台级账户为 0）';
COMMENT ON COLUMN ledger_account_tab.currency IS '币种（token symbol，native 记 NATIVE）';
COMMENT ON COLUMN ledger_account_tab.pending_balance IS '待清算余额（已确认未结算）';
COMMENT ON COLUMN ledger_account_tab.available_balance IS '可用余额';
COMMENT ON COLUMN ledger_account_tab.settled_balance IS '已结算余额';
COMMENT ON COLUMN ledger_account_tab.version IS '乐观锁版本号（余额并发更新）';
COMMENT ON COLUMN ledger_account_tab.created_at IS '创建时间';
COMMENT ON COLUMN ledger_account_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE ledger_entry_tab IS '账本流水表：复式记账分录，一业务事件借/贷两腿同号（uk=(entry_no,direction)）';
COMMENT ON COLUMN ledger_entry_tab.id IS '主键';
COMMENT ON COLUMN ledger_entry_tab.entry_no IS '分录号（幂等：PAYIN/FEE/SWEEP/GAS/SETTLE/REFUNDIN/REFUNDOUT 前缀+业务单号，借贷两腿同号）';
COMMENT ON COLUMN ledger_entry_tab.account_id IS '账户 ID（ledger_account_tab.id）';
COMMENT ON COLUMN ledger_entry_tab.merchant_id IS '商家 ID（平台级账户为 0）';
COMMENT ON COLUMN ledger_entry_tab.direction IS '记账方向：1=DEBIT 2=CREDIT';
COMMENT ON COLUMN ledger_entry_tab.amount IS '分录金额';
COMMENT ON COLUMN ledger_entry_tab.balance_after IS '记账后账户余额快照';
COMMENT ON COLUMN ledger_entry_tab.entry_type IS '业务类型：PAY_IN/FEE_DEDUCT/GAS_COST/SWEEP_OUT/VAULT_IN/SETTLE_OUT/REFUND_IN/REFUND_OUT';
COMMENT ON COLUMN ledger_entry_tab.ref_type IS '关联单据类型';
COMMENT ON COLUMN ledger_entry_tab.ref_id IS '关联单据 ID';
COMMENT ON COLUMN ledger_entry_tab.memo IS '备注';
COMMENT ON COLUMN ledger_entry_tab.occurred_at IS '业务发生时间';
COMMENT ON COLUMN ledger_entry_tab.created_at IS '创建时间';
COMMENT ON COLUMN ledger_entry_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE settlement_batch_tab IS '结算批次表（全自动，无审批态）：按 商家×币种 归集可结算余额生成打款批次';
COMMENT ON COLUMN settlement_batch_tab.id IS '批次 ID（payout_task_tab.batch_id 引用）';
COMMENT ON COLUMN settlement_batch_tab.batch_no IS '结算批次号（唯一）';
COMMENT ON COLUMN settlement_batch_tab.merchant_id IS '商家 ID（merchant_tab.id）';
COMMENT ON COLUMN settlement_batch_tab.token_addr IS '结算代币合约地址';
COMMENT ON COLUMN settlement_batch_tab.total_amount IS '结算总额';
COMMENT ON COLUMN settlement_batch_tab.fee_amount IS '手续费金额';
COMMENT ON COLUMN settlement_batch_tab.gas_cost IS 'gas 成本（平台侧信息列，不扣商户）';
COMMENT ON COLUMN settlement_batch_tab.net_amount IS '实打金额（=total_amount-fee_amount）';
COMMENT ON COLUMN settlement_batch_tab.status IS '状态：GENERATED/PAID/CONFIRMED/FAILED/CANCELED';
COMMENT ON COLUMN settlement_batch_tab.executed_at IS '打款执行时间';
COMMENT ON COLUMN settlement_batch_tab.created_at IS '创建时间';
COMMENT ON COLUMN settlement_batch_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE payout_task_tab IS '打款任务表：结算批次对应的链上打款（一批一次，打给商家 payout_addr）';
COMMENT ON COLUMN payout_task_tab.id IS '主键';
COMMENT ON COLUMN payout_task_tab.batch_id IS '结算批次 ID（settlement_batch_tab.id，唯一）';
COMMENT ON COLUMN payout_task_tab.merchant_id IS '商家 ID（merchant_tab.id）';
COMMENT ON COLUMN payout_task_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN payout_task_tab.token_addr IS '打款代币合约地址';
COMMENT ON COLUMN payout_task_tab.to_addr IS '收款地址（商家 payout_addr）';
COMMENT ON COLUMN payout_task_tab.amount IS '打款金额';
COMMENT ON COLUMN payout_task_tab.status IS '状态：PENDING/SIGNING/SENDING/CONFIRMED/FAILED';
COMMENT ON COLUMN payout_task_tab.tx_hash IS '打款交易哈希';
COMMENT ON COLUMN payout_task_tab.nonce IS '打款交易 nonce';
COMMENT ON COLUMN payout_task_tab.gas_price IS '打款交易 gas 单价';
COMMENT ON COLUMN payout_task_tab.retry_count IS '重试次数';
COMMENT ON COLUMN payout_task_tab.created_at IS '创建时间';
COMMENT ON COLUMN payout_task_tab.updated_at IS '更新时间';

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

COMMENT ON TABLE token_meta_tab IS '支付代币元数据：收银台 token 列表接口 + 建单校验合法 token';
COMMENT ON COLUMN token_meta_tab.id IS '主键';
COMMENT ON COLUMN token_meta_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN token_meta_tab.symbol IS '代币符号（如 USDT）';
COMMENT ON COLUMN token_meta_tab.name IS '代币全名';
COMMENT ON COLUMN token_meta_tab.token_addr IS '代币合约地址（唯一）';
COMMENT ON COLUMN token_meta_tab.decimals IS '代币精度';
COMMENT ON COLUMN token_meta_tab.enabled IS '是否启用：1=启用 0=停用';
COMMENT ON COLUMN token_meta_tab.created_at IS '创建时间';
COMMENT ON COLUMN token_meta_tab.updated_at IS '更新时间';
