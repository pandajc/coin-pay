-- 004: 退款申请表（晚付异常订单：订单 CLOSED 后扫链才发现入账，不回调商家，
-- 地址释放前用户可凭 EIP-712 签名申请原路退款；见 api_svr internal/refund 包注释）
-- schema 变更后重跑 `go run ./deploy/gen`

CREATE TABLE refund_tab (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  refund_no         VARCHAR(96)    NOT NULL,           -- 平台退款单号 REF:{pay_id}（确定性，重启/重放不漂移）
  pay_id            VARCHAR(64)    NOT NULL,           -- 网关支付单号（幂等键：一支付单一次退款申请）
  merchant_id       BIGINT         NOT NULL,
  merchant_order_no VARCHAR(128)   NOT NULL DEFAULT '',
  chain_id          BIGINT         NOT NULL DEFAULT 0,
  token_addr        VARCHAR(42)    NOT NULL DEFAULT '',
  amount            NUMERIC(36,18) NOT NULL DEFAULT 0, -- 退款金额=晚付实付（tx_receipt_tab.amount，全额原路退回）
  payer_addr        VARCHAR(42)    NOT NULL DEFAULT '', -- 退款收款人=签名者=原支付 tx from_addr
  tx_hash           VARCHAR(128)   NOT NULL DEFAULT '', -- 原支付交易（ORDER_CLOSED 回执）
  nonce             VARCHAR(78)    NOT NULL,            -- EIP-712 nonce（uint256 十进制串；(merchant_id,nonce) 唯一防重放）
  signature         VARCHAR(132)   NOT NULL DEFAULT '', -- 用户 EIP-712 签名（65 字节 rsv hex，留档审计）
  status            VARCHAR(16)    NOT NULL DEFAULT 'PENDING', -- PENDING/REFUNDING/REFUNDED/FAILED
  refund_tx_hash    VARCHAR(128)   NOT NULL DEFAULT '', -- 退款上链交易（执行 worker 回填，本阶段预留）
  created_at        TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_refund_pay ON refund_tab (pay_id);
CREATE UNIQUE INDEX uk_refund_nonce ON refund_tab (merchant_id, nonce);
CREATE INDEX idx_refund_status ON refund_tab (status, created_at);

COMMENT ON TABLE refund_tab IS '退款申请表（晚付异常订单）：订单 CLOSED 后扫链才发现入账，不回调商家，地址释放前用户凭 EIP-712 签名申请原路退款';
COMMENT ON COLUMN refund_tab.id IS '主键';
COMMENT ON COLUMN refund_tab.refund_no IS '平台退款单号 REF:{pay_id}（确定性，重启/重放不漂移）';
COMMENT ON COLUMN refund_tab.pay_id IS '网关支付单号（幂等键：一支付单一次退款申请，唯一）';
COMMENT ON COLUMN refund_tab.merchant_id IS '商家 ID（merchant_tab.id）';
COMMENT ON COLUMN refund_tab.merchant_order_no IS '商家订单号（透传）';
COMMENT ON COLUMN refund_tab.chain_id IS '链 ID（EIP-155 chainId）';
COMMENT ON COLUMN refund_tab.token_addr IS '退款代币合约地址';
COMMENT ON COLUMN refund_tab.amount IS '退款金额=晚付实付（tx_receipt_tab.amount，全额原路退回）';
COMMENT ON COLUMN refund_tab.payer_addr IS '退款收款人=签名者=原支付 tx from_addr';
COMMENT ON COLUMN refund_tab.tx_hash IS '原支付交易哈希（ORDER_CLOSED 回执）';
COMMENT ON COLUMN refund_tab.nonce IS 'EIP-712 nonce（uint256 十进制串；(merchant_id,nonce) 唯一防重放）';
COMMENT ON COLUMN refund_tab.signature IS '用户 EIP-712 签名（65 字节 rsv hex，留档审计）';
COMMENT ON COLUMN refund_tab.status IS '状态：PENDING=申请受理待发送 SENDING=退款交易已发等扫链确认 CONFIRMED=已上链 FAILED=失败/人工核对';
COMMENT ON COLUMN refund_tab.refund_tx_hash IS '退款上链交易哈希（执行 worker 回填）';
COMMENT ON COLUMN refund_tab.created_at IS '创建时间';
COMMENT ON COLUMN refund_tab.updated_at IS '更新时间';
