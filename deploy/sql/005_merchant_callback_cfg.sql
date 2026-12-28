-- 005: 商家级回调投递限流/信号量/熔断参数（hook.md 方案落地，见 service/callback_svr/internal/deliver）
-- 全部列 0 = 用 callback_svr yaml 默认值；运行时由 deliver 的配置缓存周期刷新热生效。
-- schema 变更后重跑 `go run ./deploy/gen`

ALTER TABLE merchant_tab
    ADD COLUMN IF NOT EXISTS cb_rate_limit           DOUBLE PRECISION NOT NULL DEFAULT 0, -- 限流 req/s（令牌桶速率）
    ADD COLUMN IF NOT EXISTS cb_rate_burst           INT NOT NULL DEFAULT 0,              -- 令牌桶 burst
    ADD COLUMN IF NOT EXISTS cb_max_concurrency      INT NOT NULL DEFAULT 0,              -- 商家并发信号量上限
    ADD COLUMN IF NOT EXISTS cb_max_overflow         INT NOT NULL DEFAULT 0,              -- 商家溢出并发上限（信号量满后的借用额度）
    ADD COLUMN IF NOT EXISTS cb_breaker_threshold    INT NOT NULL DEFAULT 0,              -- 熔断连续失败阈值（负数 = 禁用熔断）
    ADD COLUMN IF NOT EXISTS cb_breaker_base_pause_sec INT NOT NULL DEFAULT 0,            -- 熔断首次冷却秒
    ADD COLUMN IF NOT EXISTS cb_breaker_max_pause_sec  INT NOT NULL DEFAULT 0;            -- 熔断冷却封顶秒

COMMENT ON COLUMN merchant_tab.cb_rate_limit           IS '回调限流速率 req/s（令牌桶速率；0=用 callback_svr yaml 默认值）';
COMMENT ON COLUMN merchant_tab.cb_rate_burst           IS '回调令牌桶 burst 容量（0=用默认值）';
COMMENT ON COLUMN merchant_tab.cb_max_concurrency      IS '商家回调并发信号量上限（0=用默认值）';
COMMENT ON COLUMN merchant_tab.cb_max_overflow         IS '商家回调溢出并发上限（信号量满后的借用额度；0=用默认值）';
COMMENT ON COLUMN merchant_tab.cb_breaker_threshold    IS '熔断连续失败阈值（负数=禁用熔断；0=用默认值）';
COMMENT ON COLUMN merchant_tab.cb_breaker_base_pause_sec IS '熔断首次冷却秒数（0=用默认值）';
COMMENT ON COLUMN merchant_tab.cb_breaker_max_pause_sec  IS '熔断冷却封顶秒数（0=用默认值）';
