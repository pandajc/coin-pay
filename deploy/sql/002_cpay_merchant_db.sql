-- coin-pay 商户库 cpay_merchant_db（merchant_app 专用，独立于网关库）

-- 5.12 商户订单表
CREATE TABLE merchant_order_tab (
  id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_no      VARCHAR(64)    NOT NULL,
  product_id    BIGINT         NOT NULL DEFAULT 0,
  product_title VARCHAR(128)   NOT NULL DEFAULT '',
  amount        NUMERIC(36,18) NOT NULL DEFAULT 0,
  pay_id        VARCHAR(64),
  expire_at     TIMESTAMPTZ,   -- 支付单过期时间（网关建单响应带回；订单有效期与其一致）
  pay_status    VARCHAR(20)    NOT NULL DEFAULT 'CREATED',
  order_status  VARCHAR(16)    NOT NULL DEFAULT 'CREATED',
  last_callback TEXT           NOT NULL DEFAULT '',
  created_at    TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ    NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX uk_m_order_no ON merchant_order_tab (order_no);
CREATE UNIQUE INDEX uk_m_order_pay_id ON merchant_order_tab (pay_id);

COMMENT ON TABLE merchant_order_tab IS '商户订单表（merchant_app 演示商城）：订单↔网关支付单映射与回调留档';
COMMENT ON COLUMN merchant_order_tab.id IS '订单 ID（自增主键）';
COMMENT ON COLUMN merchant_order_tab.order_no IS '商户订单号（唯一）';
COMMENT ON COLUMN merchant_order_tab.product_id IS '商品 ID（product_tab.id）';
COMMENT ON COLUMN merchant_order_tab.product_title IS '商品标题快照（下单时定格）';
COMMENT ON COLUMN merchant_order_tab.amount IS '订单金额（token 最小精度）';
COMMENT ON COLUMN merchant_order_tab.pay_id IS '网关支付单号（调网关建单后回填，唯一）';
COMMENT ON COLUMN merchant_order_tab.expire_at IS '支付单过期时间（网关建单响应带回；订单有效期与其一致）';
COMMENT ON COLUMN merchant_order_tab.pay_status IS '网关支付状态：CREATED/WAITING_PAYMENT/CONFIRMED/EXPIRED/CLOSED/CANCELED';
COMMENT ON COLUMN merchant_order_tab.order_status IS '订单状态：CREATED/PAID/CLOSED';
COMMENT ON COLUMN merchant_order_tab.last_callback IS '最近一次网关回调报文（JSON 留档）';
COMMENT ON COLUMN merchant_order_tab.created_at IS '创建时间';
COMMENT ON COLUMN merchant_order_tab.updated_at IS '更新时间';

-- 商品表（merchant_app 演示商城）
CREATE TABLE product_tab (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  title      VARCHAR(128)   NOT NULL DEFAULT '',
  price      NUMERIC(36,18) NOT NULL DEFAULT 0,
  stock      INT            NOT NULL DEFAULT 0,
  status     SMALLINT       NOT NULL DEFAULT 1,
  created_at TIMESTAMPTZ    NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ    NOT NULL DEFAULT now()
);

COMMENT ON TABLE product_tab IS '商品表（merchant_app 演示商城）';
COMMENT ON COLUMN product_tab.id IS '商品 ID（自增主键）';
COMMENT ON COLUMN product_tab.title IS '商品标题';
COMMENT ON COLUMN product_tab.price IS '商品价格（token 最小精度）';
COMMENT ON COLUMN product_tab.stock IS '库存';
COMMENT ON COLUMN product_tab.status IS '状态：1=上架 0=下架';
COMMENT ON COLUMN product_tab.created_at IS '创建时间';
COMMENT ON COLUMN product_tab.updated_at IS '更新时间';
