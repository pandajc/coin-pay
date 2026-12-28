// settle_svr 定时任务：打款执行（GENERATED 批次 → cold 钱包签名上链 → RecordSettleOut）+ 对账
package cron

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/pkg/contract/token"
	"coin-pay/service/settle_svr/internal/deps"
	"coin-pay/service/settle_svr/internal/svc"
	"coin-pay/service/sign_svr/sign_client"
	"coin-pay/service/wallet_svr/wallet_client"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/zeromicro/go-zero/core/logx"
)

var (
	batchABI, _ = token.TokenMetaData.GetAbi()
)

func Start(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	if d.Chain != nil && svcCtx.Config.Chain.RpcURL != "" {
		go payoutWorker(ctx, svcCtx, d)
	} else {
		logx.Info("[settle] 未配置 Chain.RpcURL，打款关闭（GENERATED 批次保留待打款）")
	}
	go reconcileRound(ctx, svcCtx, d)
}

// payoutWorker 打款执行：GENERATED 批次 → payout_task（uk batch_id 幂等）→
// cold 钱包签 token transfer(net → payout_addr) → PAID/CONFIRMED → wallet RecordSettleOut
func payoutWorker(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	t := time.NewTicker(time.Duration(svcCtx.Config.Settle.IntervalMs) * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			payoutOnce(ctx, svcCtx, d)
		}
	}
}

func payoutOnce(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	q := d.Query
	var batches []model.SettlementBatchTab
	if err := q.SettlementBatchTab.WithContext(ctx).
		Where(q.SettlementBatchTab.Status.Eq("GENERATED")).
		Order(q.SettlementBatchTab.ID).Limit(5).Scan(&batches); err != nil || len(batches) == 0 {
		return
	}

	for _, b := range batches {
		// 打款地址：批次打款时从 merchant_tab 快照
		m, err := q.MerchantTab.WithContext(ctx).Where(q.MerchantTab.ID.Eq(b.MerchantID)).First()
		if err != nil {
			logx.Errorf("[settle] merchant %d: %v", b.MerchantID, err)
			continue
		}
		if m.PayoutAddr == "" {
			logx.Errorf("[settle] merchant %d 无 payout_addr，跳过 batch=%s", b.MerchantID, b.BatchNo)
			continue
		}
		// payout_task 建（uk batch_id 幂等）；已存在 PENDING → 复用执行（D2 重试死锁修复）
		task, created, tErr := d.Repos.Payout.CreateOrGet(ctx, &model.PayoutTaskTab{
			BatchID: b.ID, MerchantID: b.MerchantID, ChainID: svcCtx.Config.Chain.ChainID,
			TokenAddr: b.TokenAddr, ToAddr: m.PayoutAddr, Amount: b.NetAmount,
			Status: consts.PayoutPending,
		})
		if tErr != nil {
			logx.Errorf("[settle] payout task %s: %v", b.BatchNo, tErr)
			continue
		}
		_, _ = created, task
		if _, err := d.Repos.Batch.MarkPaid(ctx, b.ID); err != nil {
			logx.Errorf("[settle] mark paid %s: %v", b.BatchNo, err)
		}

		// 签名+广播+确认（cold 钱包）
		txHash, err := transferToken(ctx, svcCtx, d.Chain, d.Signer, "wallet:cold", b.TokenAddr, m.PayoutAddr, b.NetAmount)
		if err != nil {
			logx.Errorf("[settle] batch=%s 打款失败: %v（任务留 PENDING 重试）", b.BatchNo, err)
			_ = d.Repos.Batch.RollbackToGenerated(ctx, b.ID)
			continue
		}
		now := time.Now()
		if err := d.Repos.Payout.MarkConfirmed(ctx, b.ID, txHash); err != nil {
			logx.Errorf("[settle] payout confirm %s: %v", b.BatchNo, err)
		}
		_ = d.Repos.Batch.MarkConfirmed(ctx, b.ID, now)

		// 回写 wallet 记账（SETTLE_OUT）
		if _, err := d.Wallet.RecordSettleOut(ctx, &wallet_client.RecordSettleOutReq{
			BatchNo: b.BatchNo, MerchantId: b.MerchantID, Currency: b.TokenAddr,
			Amount: b.NetAmount, ToAddr: m.PayoutAddr,
		}); err != nil {
			logx.Errorf("[settle] RecordSettleOut %s: %v", b.BatchNo, err)
		}
		logx.Infof("[settle] batch=%s 打款完成 %s %s → %s tx=%s",
			b.BatchNo, b.NetAmount, b.TokenAddr, m.PayoutAddr, txHash)

		// TODO(td_v3 §4.9 预留，2026-12-22 用户指示暂不实现)：结算完成 Webhook——
		// 此处向商家 callback_url HMAC 签名 POST settlement.completed 事件
		// （签名串 timestamp\+"\n"\+body，复用 common/hmac；投递/重试可参考 callback_svr 管线）
	}
}

// transferToken 构造 1559 交易 → sign_svr 签名 → 广播 → 等收据
func transferToken(ctx context.Context, svcCtx *svc.ServiceContext, chainC *chain.Client, signer sign_client.Sign, keyRef, tokenAddr, toAddr, amountStr string) (string, error) {
	c := chainC
	chainID := new(big.Int).SetInt64(svcCtx.Config.Chain.ChainID)
	tokAddr := common.HexToAddress(tokenAddr)
	to := common.HexToAddress(toAddr)

	amount, err := chain.Decimal18ToWei(amountStr)
	if err != nil {
		return "", err
	}
	abiTok, err := token.TokenMetaData.GetAbi()
	if err != nil {
		return "", err
	}
	data, err := abiTok.Pack("transfer", to, amount)
	if err != nil {
		return "", err
	}

	// from = cold 钱包地址（sign_svr 引导生成）
	resp, err := signer.GetWalletAddress(ctx, &sign_client.GetWalletAddressReq{KeyRef: "wallet:cold"})
	if err != nil {
		return "", fmt.Errorf("cold addr: %w", err)
	}
	from := common.HexToAddress(resp.Addr)

	gasP, err := c.SuggestGas(ctx)
	if err != nil {
		return "", err
	}
	gas, err := c.EstimateGas(ctx, from, &tokAddr, big.NewInt(0), data)
	if err != nil {
		return "", err
	}
	nonce, err := c.PendingNonce(ctx, from)
	if err != nil {
		return "", err
	}
	unsigned := types.NewTx(&types.DynamicFeeTx{
		ChainID: chainID, Nonce: nonce,
		GasTipCap: gasP.TipCap, GasFeeCap: gasP.FeeCap, Gas: gas,
		To: &tokAddr, Value: big.NewInt(0), Data: data,
	})
	raw, err := unsigned.MarshalBinary()
	if err != nil {
		return "", err
	}
	signed, err := signer.SignRawTx(ctx, &sign_client.SignRawTxReq{
		ChainId: chainID.Int64(), KeyRef: keyRef, UnsignedTx: raw,
	})
	if err != nil {
		return "", err
	}
	txHash, err := c.SendRawSignedTx(ctx, signed.SignedTx)
	if err != nil {
		return "", err
	}
	if _, err := c.WaitMined(ctx, txHash, 60*time.Second); err != nil {
		return txHash, err
	}
	return txHash, nil
}

// reconcileRound 对账（DB 三账简版）：Σ借 = Σ贷（借贷平衡）+ 商户三层余额非负
// （链上余额核对【预留 2026-12-22 用户指示暂不实现】：冷钱包/归集钱包实际余额 vs 账本，
// 依赖归集/入库全部落地后口径一致）
func reconcileRound(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	interval := time.Duration(svcCtx.Config.Settle.ReconcileMinutes) * time.Minute
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			reconcileOnce(ctx, svcCtx, d)
		}
	}
}

func reconcileOnce(ctx context.Context, svcCtx *svc.ServiceContext, d *deps.Deps) {
	debit, credit, neg, err := d.Repos.Ledger.ReconcileTotals(ctx)
	if err != nil {
		logx.Errorf("[reconcile] %v", err)
		return
	}
	balanced := debit == credit && neg == 0
	// 结果落库（td_v3 §4.9：结果落库+告警；append-only，wallet_svr 结算批次按当日不平账冻结）
	detail := ""
	if !balanced {
		detail = fmt.Sprintf("Σ借-Σ贷差异或负余额账户，负余额=%d（当日冻结新批次，运营介入）", neg)
	}
	if err := d.Repos.Reconcile.Insert(ctx, &model.ReconcileResultTab{
		Balanced: balanced, DebitTotal: debit, CreditTotal: credit,
		NegativeAccounts: int32(neg), Detail: detail,
	}); err != nil {
		logx.Errorf("[reconcile] 结果落库失败: %v", err)
	}
	if !balanced {
		logx.Errorf("[reconcile] 不平账! Σ借=%s Σ贷=%s 负余额账户=%d（已落库，当日冻结新批次生成）", debit, credit, neg)
		return
	}
	logx.Infof("[reconcile] 三账平衡 Σ=%s ✓（负余额账户=0，结果已落库）", debit)
}
