// Package refund 退款执行器（晚付异常订单原路退款，td_v3 §退款）
//
// 申请侧（api_svr）：用户 EIP-712 签名 → 资格校验（订单 CLOSED + ORDER_CLOSED 回执 +
// 地址未释放 + 签名者==原支付者）→ refund_tab 幂等落库（PENDING）。
//
// 本执行器每轮（进程内单飞）：
//  1. 取退款钱包地址 wallet:refund（sign_svr 引导生成，**固定单一来源**：
//     扫链按 from=退款钱包 即可识别"这是退款操作"）
//  2. 取待发送行：PENDING（新申请）+ SENDING 且 refund_tx_hash 空（签名前崩溃恢复，
//     交易必未广播，重发安全）；已带哈希的 SENDING 不进列表（广播结果未知，禁自动重发）
//  3. CAS PENDING→SENDING 占位 → ERC20 transfer(payer, amount) → sign_svr(wallet:refund) 签名
//     → **先落 refund_tx_hash 再广播**（崩溃窗口内扫链仍能按哈希确认，防"钱已上链状态未推进"）
//  4. 状态推进归扫链：handleRefundLog 按哈希命中 → CONFIRMED；未按哈希命中的退款钱包出账
//     按 (收款人,代币,金额) 语义兜底匹配
//  5. SENDING 带哈希超 30min 未确认 → 仅告警转人工（此时重发有双花风险）
//
// 运营注资：退款钱包需持有各代币余额 + native gas（本地演示见 chain_svr.yaml 注释）。
package refund

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/pkg/contract/token"
	"coin-pay/service/chain_svr/internal/svc"
	"coin-pay/service/sign_svr/sign_client"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/zeromicro/go-zero/core/logx"
)

var tokenABI, _ = token.TokenMetaData.GetAbi()

type Refunder struct {
	Svc    *svc.ServiceContext
	query  *query.Query
	repos  *repo.Repos
	signer sign_client.Sign
	chain  *chain.Client
	mu     chan struct{}

	walletAddr common.Address // wallet:refund（固定退款出金钱包）
}

func New(c *svc.ServiceContext, query *query.Query, repos *repo.Repos, signer sign_client.Sign, chainClient *chain.Client) *Refunder {
	return &Refunder{Svc: c, query: query, repos: repos, signer: signer, chain: chainClient, mu: make(chan struct{}, 1)}
}

func (r *Refunder) Enabled() bool { return r.chain != nil && r.Svc.Config.Chain.RpcURL != "" }

func (r *Refunder) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := r.round(ctx); err != nil {
				logx.Errorf("[refund] %v（下轮重试）", err)
			}
		}
	}
}

func (r *Refunder) round(ctx context.Context) error {
	select {
	case r.mu <- struct{}{}:
	default:
		return nil
	}
	defer func() { <-r.mu }()

	if r.walletAddr == (common.Address{}) {
		resp, err := r.signer.GetWalletAddress(ctx, &sign_client.GetWalletAddressReq{KeyRef: "wallet:" + consts.WalletRefRefund})
		if err != nil {
			return fmt.Errorf("GetWalletAddress(refund): %w", err)
		}
		r.walletAddr = common.HexToAddress(resp.Addr)
		logx.Infof("[refund] 退款钱包: %s（需运营注资：gas + 各代币余额）", r.walletAddr.Hex())
	}

	// stale 告警：SENDING 带哈希超阈值未确认 → 转人工（不自动重发，防双花）
	stale, err := r.repos.Refund.ListStaleSending(ctx, time.Now().Add(-time.Duration(consts.RefundStaleMinutes)*time.Minute))
	if err != nil {
		return err
	}
	for _, row := range stale {
		logx.Errorf("[refund] STALE: pay=%s refund=%s tx=%s 超过 %d 分钟未确认（人工核对链上结果）",
			row.PayID, row.RefundNo, row.RefundTxHash, consts.RefundStaleMinutes)
	}

	rows, err := r.repos.Refund.ListForSend(ctx, 5)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Status == consts.RefundPending {
			ok, cErr := r.repos.Refund.Claim(ctx, row.PayID)
			if cErr != nil {
				return cErr
			}
			if !ok {
				continue // 并发被抢先
			}
		}
		if err := r.sendOnce(ctx, row); err != nil {
			logx.Errorf("[refund] send pay=%s refund=%s: %v（SENDING 保留，可恢复行下轮重试）",
				row.PayID, row.RefundNo, err)
		}
	}
	return nil
}

// sendOnce 签名 → 落哈希 → 广播（签名前崩溃：hash 空 → 下轮 ListForSend 重入本函数）
func (r *Refunder) sendOnce(ctx context.Context, row model.RefundTab) error {
	payer := common.HexToAddress(row.PayerAddr)
	tokenAddr := common.HexToAddress(row.TokenAddr)
	amount, err := chain.Decimal18ToWei(row.Amount)
	if err != nil {
		return fmt.Errorf("parse amount %q: %w", row.Amount, err)
	}
	data, err := tokenABI.Pack("transfer", payer, amount)
	if err != nil {
		return fmt.Errorf("pack transfer: %w", err)
	}

	c := r.chain
	chainID := new(big.Int).SetInt64(r.Svc.Config.Chain.ChainID)
	gasP, err := c.SuggestGas(ctx)
	if err != nil {
		return err
	}
	gas, err := c.EstimateGas(ctx, r.walletAddr, &tokenAddr, big.NewInt(0), data)
	if err != nil {
		return fmt.Errorf("estimate gas（退款钱包缺 gas/代币余额? addr=%s）: %w", r.walletAddr.Hex(), err)
	}
	nonce, err := c.PendingNonce(ctx, r.walletAddr)
	if err != nil {
		return err
	}
	unsigned := types.NewTx(&types.DynamicFeeTx{
		ChainID: chainID, Nonce: nonce,
		GasTipCap: gasP.TipCap, GasFeeCap: gasP.FeeCap,
		Gas: gas, To: &tokenAddr, Value: big.NewInt(0), Data: data,
	})
	raw, err := unsigned.MarshalBinary()
	if err != nil {
		return err
	}
	resp, err := r.signer.SignRawTx(ctx, &sign_client.SignRawTxReq{
		ChainId: chainID.Int64(), KeyRef: "wallet:" + consts.WalletRefRefund, UnsignedTx: raw,
	})
	if err != nil {
		return fmt.Errorf("sign via sign_svr: %w", err)
	}

	// 解出签名交易哈希，广播前落库（MarkTxIfEmpty：已带哈希说明另一轮已占位，不覆盖不重发）
	var signed types.Transaction
	if err := signed.UnmarshalBinary(resp.SignedTx); err != nil {
		return fmt.Errorf("unmarshal signed tx: %w", err)
	}
	txHash := signed.Hash().Hex()
	ok, err := r.repos.Refund.MarkTxIfEmpty(ctx, row.PayID, txHash)
	if err != nil {
		return err
	}
	if !ok {
		logx.Infof("[refund] pay=%s 已带 tx_hash，跳过重复发送", row.PayID)
		return nil
	}
	if _, err := c.SendRawSignedTx(ctx, resp.SignedTx); err != nil {
		return fmt.Errorf("broadcast tx=%s: %w（哈希已落库，结果未知由 stale 告警兜底）", txHash, err)
	}
	logx.Infof("[refund] pay=%s refund=%s 退款已广播 tx=%s to=%s amount=%s（等扫链确认）",
		row.PayID, row.RefundNo, txHash, payer.Hex(), row.Amount)
	return nil
}
