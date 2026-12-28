-- 008: 商户库表/字段注释同步（cpay_merchant_db）—— 由 002 中的 COMMENT 语句汇总生成
-- 在 DBX 桌面端编辑器选中 cpay_merchant_db 手动执行本文件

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
COMMENT ON TABLE product_tab IS '商品表（merchant_app 演示商城）';
COMMENT ON COLUMN product_tab.id IS '商品 ID（自增主键）';
COMMENT ON COLUMN product_tab.title IS '商品标题';
COMMENT ON COLUMN product_tab.price IS '商品价格（token 最小精度）';
COMMENT ON COLUMN product_tab.stock IS '库存';
COMMENT ON COLUMN product_tab.status IS '状态：1=上架 0=下架';
COMMENT ON COLUMN product_tab.created_at IS '创建时间';
COMMENT ON COLUMN product_tab.updated_at IS '更新时间';
