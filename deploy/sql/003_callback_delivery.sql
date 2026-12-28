-- 003: callback_svr 投递管线重构（票模型 + 商家熔断）
-- 见 service/callback_svr/internal/deliver 包注释；schema 变更后重跑 `go run ./deploy/gen`

-- 1) 全局到期扫描索引：现有 idx_callback_m_status_retry 前缀是 merchant_id，
--    对"谁到期了"的全局扫描（status + next_retry_at <= now）使不上力
CREATE INDEX IF NOT EXISTS idx_callback_status_retry
    ON callback_log_tab (status, next_retry_at);

-- 2) 运营手动关停：置位后该商家回调直接 DEAD（商家弃用/换地址，属运营动作，
--    不做自动判定；熔断负责临时故障，这里负责永久弃用）
ALTER TABLE merchant_tab
    ADD COLUMN IF NOT EXISTS callback_disabled BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN merchant_tab.callback_disabled IS '运营手动关停回调：TRUE=该商家回调直接置 DEAD（商家弃用/换地址等永久动作，非熔断临时故障）';
