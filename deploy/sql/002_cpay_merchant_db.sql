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
