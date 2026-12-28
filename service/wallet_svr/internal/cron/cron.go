// wallet_svr 定时任务与常驻消费者：地址补给 / 结算批次 / 地址释放 / 兜底扫描 / 账本消费
package cron

import (
	"context"
	"encoding/json"
	"time"

	"coin-pay/common/consts"
	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/derive"
	"coin-pay/service/wallet_svr/internal/ledger"
	"coin-pay/service/wallet_svr/internal/svc"

	"github.com/zeromicro/go-zero/core/logx"
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	go deriveRound(ctx, svcCtx, d.Deriver) // 地址池自动补给（父子派生）
	go ledgerConsume(ctx, svcCtx, d)       // 消费 payment.confirmed / sweep.batch.confirmed
	go settleBatchRound(ctx, svcCtx, d)    // 结算批次生成（Pending→Available→GENERATED）
	go releaseAddress(ctx, svcCtx, d)      // SWEEPED + 冷却期满 → FREE
	go sweepBackfill(ctx, svcCtx, d)       // sweep.batch 事件丢失兜底（sweep_tx 对账）
	go refundBookingRound(ctx, svcCtx, d)  // 退款记账轮（REFUND_IN/REFUND_OUT，幂等兜底拉取）
}

// deriveRound 地址池自动补给：每 CheckIntervalMs 检查各链 FREE 水位，
// ≤ MinAvailable 时经 sign_svr 批量生成父地址 + 批量派生子地址入池
func deriveRound(ctx context.Context, svcCtx *svc.ServiceContext, deriver *derive.Deriver) {
	interval := time.Duration(svcCtx.Config.Derive.CheckIntervalMs) * time.Millisecond
	if interval <= 0 {
		interval = time.Minute
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			for _, chainID := range deriver.Chains() {
				added, err := deriver.EnsureAvailable(ctx, chainID)
				if err != nil {
					logx.Errorf("[derive] chain=%d 补给失败: %v（下轮重试）", chainID, err)
					continue
				}
				if added > 0 {
					logx.Infof("[derive] chain=%d 补给完成 +%d", chainID, added)
				}
			}
		}
	}
}

// ledgerConsume 账本记账（payment.confirmed）+ 归集结果（sweep.batch.confirmed）
func ledgerConsume(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	if err := ledger.New(svcCtx.Config, d.Query, svcCtx.DB, d.Broker, d.Repos).Start(ctx); err != nil {
		logx.Errorf("[ledger] consumer exit: %v", err)
	}
}

// settleBatchRound 结算批次生成（td_v3 §4.8：Pending 全额流转 Available → GENERATED 批次 → 事件）
func settleBatchRound(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	lg := ledger.New(svcCtx.Config, d.Query, svcCtx.DB, d.Broker, d.Repos)
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := lg.GenerateSettlementBatches(ctx); err != nil {
				logx.Errorf("[settle-batch] %v", err)
			}
		}
	}
}

// releaseAddress 地址冷却释放：冷却期满（reuse_ready_at ≤ now）且余额快照=0 → FREE。
// 覆盖两类：SWEEPED（归集完成，SetSweeped 置冷却起点）与 BOUND（未付款终态单
// CLOSED/CANCELED，order_svr SetClosedAddrCooldown 置冷却起点）。
// 释放校验（td_v3 §4.5）：balance 快照非零 = 冷却期收到异常资金（晚付/重复付），
// 阻拦释放 → 地址保持 SWEEPED/BOUND + tx_receipt MISMATCH 待人工；快照由 chain_svr
// balanceSnapshotRound 刷新（sweep 清空后 0 会及时写回，冷却 ≥ 5min ≫ 快照间隔）。
// wallet_svr 是地址状态唯一写者。
func releaseAddress(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	q := d.Query
	t := time.NewTicker(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := time.Now()
			res, err := q.AddressPoolTab.WithContext(ctx).
				Where(q.AddressPoolTab.Status.In(consts.AddrSweeped, consts.AddrBound),
					q.AddressPoolTab.ReuseReadyAt.IsNotNull(),
					q.AddressPoolTab.ReuseReadyAt.Lte(now),
					q.AddressPoolTab.Balance.Eq("0")).
				Updates(map[string]interface{}{"status": consts.AddrFree, "bound_pay_id": ""})
			if err != nil {
				logx.Errorf("[release] %v", err)
				continue
			}
			if res.RowsAffected > 0 {
				logx.Infof("[release] %d 个地址冷却期满 → FREE 可复用", res.RowsAffected)
			}
		}
	}
}

// sweepBackfill sweep.batch 事件丢失兜底：sweep_tx CONFIRMED 且对应地址未推进 → 补推 SWEEPED
// （地址状态为 wallet_svr 唯一写者；SWEEP_OUT 分录明细依赖事件，此兜底只保地址状态收敛）
func sweepBackfill(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			rows, err := d.Repos.SweepTx.ListStaleConfirmedBatches(ctx, 20)
			if err != nil {
				continue
			}
			for _, row := range rows {
				var addrs []string
				if json.Unmarshal([]byte(row.FromAddrs), &addrs) != nil {
					continue
				}
				r := struct{ BatchID string }{row.BatchID}
				now := time.Now()
				for _, a := range addrs {
					// 仅推进 SWEEPING（广播后崩溃卡住的中间态）。
					// BOUND 不得碰：地址复用后，历史批次的 from_addrs 会命中新绑定的地址，
					// 盲推会把带资金的新绑定误标 SWEEPED → 释放 → 资金滞留 FREE（实测踩坑）。
					// BOUND 上未扫资金属 collectPending（新归集）的职责。
					res, err := d.Query.AddressPoolTab.WithContext(ctx).
						Where(d.Query.AddressPoolTab.Addr.Eq(a),
							d.Query.AddressPoolTab.Status.Eq(consts.AddrSweeping)).
						Updates(map[string]interface{}{"status": consts.AddrSweeped, "reuse_ready_at": now})
					if err == nil && res.RowsAffected > 0 {
						logx.Infof("[backfill] batch=%s 地址 %s 补推进 SWEEPED", r.BatchID, a)
					}
				}
			}
		}
	}
}

// refundBookingRound 退款记账轮：晚付到账（ORDER_CLOSED 回执）REFUND_IN + 退款出金
// （refund CONFIRMED）REFUND_OUT。轮询拉取而非事件驱动：记账是最终一致（≤30s 延迟），
// entry_no 幂等可重入，重启/丢事件天然自愈。地址余额快照职责移至 chain_svr（唯一有链客户端方）。
func refundBookingRound(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	lg := ledger.New(svcCtx.Config, d.Query, svcCtx.DB, d.Broker, d.Repos)
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := lg.RefundBookingRound(ctx); err != nil {
				logx.Errorf("[refund-ledger] %v（下轮重试）", err)
			}
		}
	}
}
