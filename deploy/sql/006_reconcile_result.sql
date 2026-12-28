-- 006: 每日对账结果落库（td_v3 §4.9：结果落库+告警；不平账当天自动冻结新批次生成）
-- 写入方 settle_svr reconcileRound（append-only 对账流水）；读取方 wallet_svr 结算批次生成
-- （最新一条当日 balanced=false → 跳过生成，见 wallet_svr/internal/ledger GenerateSettlementBatches）。
-- schema 变更后重跑 `go run ./deploy/gen`

CREATE TABLE IF NOT EXISTS reconcile_result_tab (
  id                BIGSERIAL PRIMARY KEY,
  ran_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  balanced          BOOLEAN NOT NULL,                     -- Σ借=Σ贷 且 无负余额账户
  debit_total       NUMERIC(36,18) NOT NULL DEFAULT 0,    -- Σ借
  credit_total      NUMERIC(36,18) NOT NULL DEFAULT 0,    -- Σ贷
  negative_accounts INT NOT NULL DEFAULT 0,               -- 负余额账户数
  detail            TEXT NOT NULL DEFAULT ''              -- 差异说明（预留，人工介入备注）
);

CREATE INDEX IF NOT EXISTS idx_reconcile_ran_at ON reconcile_result_tab (ran_at);

COMMENT ON TABLE reconcile_result_tab IS '每日对账结果（settle_svr 对账流水，append-only；当日不平账自动冻结新结算批次生成）';
COMMENT ON COLUMN reconcile_result_tab.id IS '主键';
COMMENT ON COLUMN reconcile_result_tab.ran_at IS '对账执行时间';
COMMENT ON COLUMN reconcile_result_tab.balanced IS '是否平账：Σ借=Σ贷 且 无负余额账户';
COMMENT ON COLUMN reconcile_result_tab.debit_total IS 'Σ借（借方总额）';
COMMENT ON COLUMN reconcile_result_tab.credit_total IS 'Σ贷（贷方总额）';
COMMENT ON COLUMN reconcile_result_tab.negative_accounts IS '负余额账户数';
COMMENT ON COLUMN reconcile_result_tab.detail IS '差异说明（预留，人工介入备注）';
