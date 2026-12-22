// Package scan 扫链：轮询 ERC20 Transfer → 命中本系统地址 → 判定 → 事件分发（td_v3 §4.2）
//
//	检查点：chain_checkpoint_tab（DB 记忆扫描位置，重启续扫，条件更新推进）
//	判定（chain_svr 有全库上下文）：金额≥应付 且 WAITING_PAYMENT → 确认（多付标记）；
//	EXPIRED 缓冲期内 → 复活（late）；欠付/重复付/已终态 → tx_receipt MISMATCH 两级分级；
//	无绑定地址 → 仅记录备案（review_flag=0）
//	分发：确认结果经 Kafka payment.confirmed 发给 order_svr（状态机）/wallet_svr（记账）/
//	callback_svr（回调商家）；广播失败的行 processed=0，由补发扫描兜底重投
package scan

import (
	"context"
	"fmt"
	"time"

	"coin-pay/common/chain"
	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/query"
	"coin-pay/common/dao/repo"
	"coin-pay/common/mq"
	"coin-pay/service/chain_svr/internal/svc"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/zeromicro/go-zero/core/logx"
)

// ConfirmedPayload payment.confirmed 负载（callback_svr deliver.EventPayload 为其子集）
type ConfirmedPayload struct {
	PayID       string `json:"pay_id"`  // 网关支付单号
	TxHash      string `json:"tx_hash"` // 用户支付交易
	Amount      string `json:"amount"`  // 实付（18 位 decimal）
	ChainID     int64  `json:"chain_id"`
	Token       string `json:"token"`    // token 合约地址
	Late        bool   `json:"late"`     // EXPIRED 缓冲期复活
	Overpaid    bool   `json:"overpaid"` // 多付
	ConfirmedAt string `json:"confirmed_at"`
}

type Scanner struct {
	Svc    *svc.ServiceContext
	query  *query.Query
	repos  *repo.Repos
	broker *mq.Broker
	chainC *chain.Client
	tokens []common.Address
	mu     chan struct{}
}

func New(c *svc.ServiceContext, query *query.Query, repos *repo.Repos, broker *mq.Broker, chainC *chain.Client) *Scanner {
	toks := make([]common.Address, 0, len(c.Config.Chain.TokenAddrs))
	for _, t := range c.Config.Chain.TokenAddrs {
		if t != "" {
			toks = append(toks, common.HexToAddress(t))
		}
	}
	return &Scanner{Svc: c, query: query, repos: repos, broker: broker, chainC: chainC, tokens: toks, mu: make(chan struct{}, 1)}
}

// Enabled TokenAddrs/RpcURL 未配置时跳过（本地无 anvil 不刷错误日志）
func (s *Scanner) Enabled() bool {
	return s.Svc.Config.Chain.RpcURL != "" && len(s.tokens) > 0 && s.chainC != nil
}

func (s *Scanner) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.republishPending(ctx); err != nil {
				logx.Errorf("[scan] republish: %v", err)
			}
			if err := s.scanOnce(ctx); err != nil {
				logx.Errorf("[scan] %v（下轮重试）", err)
			}
		}
	}
}

// republishPending 发布失败的确认事件补发（processed=0，td_v3 §9.7 崩溃恢复）
func (s *Scanner) republishPending(ctx context.Context) error {
	var rows []model.TxReceiptTab
	if err := s.query.TxReceiptTab.WithContext(ctx).
		Where(s.query.TxReceiptTab.Processed.Eq(0),
			s.query.TxReceiptTab.Status.Eq(consts.ReceiptConfirmed),
			s.query.TxReceiptTab.BoundPayID.Neq("")).
		Order(s.query.TxReceiptTab.ID).
		Limit(100).
		Scan(&rows); err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.publishConfirmed(ctx, r.BoundPayID, r.TxHash, r.Amount, r.TokenAddr, false, false); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scanner) scanOnce(ctx context.Context) error {
	select {
	case s.mu <- struct{}{}:
	default:
		return nil
	}
	defer func() { <-s.mu }()

	cfg := s.Svc.Config
	// confirmations=0 允许（anvil 即时出块场景：付款交易本身就是最新块，
	// 缓冲>0 会导致"最新块永远扫不到"，直到有下一笔交易）
	confirmations := uint64(cfg.Chain.Confirmations)
	maxRange := uint64(cfg.Scan.MaxRangeBlocks)
	if maxRange == 0 {
		maxRange = 5000
	}

	latest, err := s.chainC.LatestBlock(ctx)
	if err != nil {
		return err
	}
	target := int64(latest - confirmations)

	q := s.query
	cp, err := q.ChainCheckpointTab.WithContext(ctx).
		Where(q.ChainCheckpointTab.ChainID.Eq(cfg.Chain.ChainID)).First()
	if err != nil {
		cp = &model.ChainCheckpointTab{ChainID: cfg.Chain.ChainID, LastBlock: cfg.Scan.StartBlock}
		if cfg.Scan.StartBlock == 0 {
			cp.LastBlock = target
		}
		if err := q.ChainCheckpointTab.WithContext(ctx).Create(cp); err != nil {
			return fmt.Errorf("create checkpoint: %w", err)
		}
		logx.Infof("[scan] chain=%d checkpoint 初始化: %d", cfg.Chain.ChainID, cp.LastBlock)
		return nil
	}

	from := cp.LastBlock + 1
	if from > target {
		return nil
	}
	to := from + int64(maxRange) - 1
	if to > target {
		to = target
	}

	logs, err := s.chainC.FilterTransferLogs(ctx, s.tokens, uint64(from), uint64(to))
	if err != nil {
		return err
	}
	handled := 0
	for _, l := range logs {
		if err := s.handleLog(ctx, l); err != nil {
			logx.Errorf("[scan] handle tx=%s log=%d: %v", l.TxHash.Hex(), l.Index, err)
			continue
		}
		handled++
	}
	if err := s.advanceCheckpoint(ctx, cp, to); err != nil {
		return err
	}
	if len(logs) > 0 {
		logx.Infof("[scan] chain=%d blocks=[%d,%d] logs=%d handled=%d",
			cfg.Chain.ChainID, from, to, len(logs), handled)
	}
	return nil
}

func (s *Scanner) handleLog(ctx context.Context, l types.Log) error {
	from, to, amount, err := chain.ParseTransferLog(l)
	if err != nil {
		return err
	}
	q := s.query

	// 幂等：tx_hash 唯一（用户支付交易一对一）
	cnt, err := q.TxReceiptTab.WithContext(ctx).
		Where(q.TxReceiptTab.TxHash.Eq(l.TxHash.Hex())).Count()
	if err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}

	// 布隆（P2）落地前先 DB 直查：地址是否本系统
	pool, err := q.AddressPoolTab.WithContext(ctx).
		Where(q.AddressPoolTab.Addr.Eq(to.Hex())).First()
	if err != nil {
		return nil // 非本系统地址（全网噪音），静默丢弃
	}

	receipt := &model.TxReceiptTab{
		ChainID:       s.Svc.Config.Chain.ChainID,
		TxHash:        l.TxHash.Hex(),
		LogIndex:      int32(l.Index),
		BlockNumber:   int64(l.BlockNumber),
		BlockHash:     l.BlockHash.Hex(),
		TxIndex:       int32(l.TxIndex),
		FromAddr:      from.Hex(),
		ToAddr:        to.Hex(),
		TokenAddr:     l.Address.Hex(),
		Amount:        chain.WeiToDecimal18(amount),
		Status:        consts.ReceiptConfirmed,
		Confirmations: int32(s.Svc.Config.Chain.Confirmations),
		BoundPayID:    pool.BoundPayID,
	}

	if pool.BoundPayID == "" {
		// 已释放/无绑定地址收到转账 → 仅记录备案（review_flag=0，不发事件）
		receipt.Status, receipt.ReviewFlag, receipt.MismatchReason = consts.ReceiptMismatch, consts.ReviewLogOnly, consts.MismatchAddrReleased
		return s.insertReceipt(ctx, receipt)
	}
	pay, err := q.PaymentsTab.WithContext(ctx).
		Where(q.PaymentsTab.PayID.Eq(pool.BoundPayID)).First()
	if err != nil {
		return fmt.Errorf("load payment %s: %w", pool.BoundPayID, err)
	}

	expected, err := chain.Decimal18ToWei(pay.ExpectedAmount)
	if err != nil {
		return fmt.Errorf("parse expected_amount %q: %w", pay.ExpectedAmount, err)
	}

	switch {
	case pay.Status == consts.PayStatusWaitingPayment && amount.Cmp(expected) >= 0:
		// 正常确认（多付在事件里标记，order_svr 消费时落库 overpaid_flag）
		if err := s.insertReceipt(ctx, receipt); err != nil {
			return err
		}
		return s.publishConfirmed(ctx, pay.PayID, receipt.TxHash, receipt.Amount,
			receipt.TokenAddr, false, amount.Cmp(expected) > 0)
	case pay.Status == consts.PayStatusExpired && amount.Cmp(expected) >= 0:
		// 扫链缓冲期复活（late；状态推进由 order_svr 消费事件完成）
		if err := s.insertReceipt(ctx, receipt); err != nil {
			return err
		}
		err = s.publishConfirmed(ctx, pay.PayID, receipt.TxHash, receipt.Amount,
			receipt.TokenAddr, true, amount.Cmp(expected) > 0)
		logx.Infof("[scan] LATE 复活事件: pay=%s tx=%s", pay.PayID, receipt.TxHash)
		return err
	case pay.Status == consts.PayStatusWaitingPayment:
		receipt.Status, receipt.ReviewFlag, receipt.MismatchReason = consts.ReceiptMismatch, consts.ReviewPending, consts.MismatchAmountUnder
	case pay.Status == consts.PayStatusConfirmed:
		receipt.Status, receipt.ReviewFlag, receipt.MismatchReason = consts.ReceiptMismatch, consts.ReviewPending, consts.MismatchDoublePay
	default:
		receipt.Status, receipt.ReviewFlag, receipt.MismatchReason = consts.ReceiptMismatch, consts.ReviewPending, consts.MismatchOrderClosed
	}
	return s.insertReceipt(ctx, receipt)
}

func (s *Scanner) insertReceipt(ctx context.Context, r *model.TxReceiptTab) error {
	if err := s.query.TxReceiptTab.WithContext(ctx).Create(r); err != nil {
		// 唯一键冲突 = 已处理（并发/重放），幂等跳过
		logx.Infof("[scan] receipt exists tx=%s/%d", r.TxHash, r.LogIndex)
		return nil
	}
	if r.Status == "MISMATCH" {
		logx.Errorf("[scan] 异常资金: %s %s amount=%s pay=%s reason=%s review=%d",
			r.TxHash, r.ToAddr, r.Amount, r.BoundPayID, r.MismatchReason, r.ReviewFlag)
	}
	return nil
}

// publishConfirmed 发 payment.confirmed（order_svr 状态机 / wallet_svr 记账 / callback_svr 回调）
// 全部成功后置 processed=1；发布失败保持 0，由 republishPending 兜底补发
func (s *Scanner) publishConfirmed(ctx context.Context, payID, txHash, amount, token string, late, overpaid bool) error {
	evt, err := mq.NewEvent(consts.EventPaymentConfirmed, payID, ConfirmedPayload{
		PayID: payID, TxHash: txHash, Amount: amount,
		ChainID: s.Svc.Config.Chain.ChainID, Token: token,
		Late: late, Overpaid: overpaid,
		ConfirmedAt: time.Now().Format(time.RFC3339),
	})
	if err != nil {
		return err
	}
	if err := s.broker.Publish(ctx, mq.TopicPaymentConfirmed, evt); err != nil {
		logx.Errorf("[scan] publish payment.confirmed %s: %v（processed=0 将补发）", payID, err)
		return nil // 不阻塞扫链，processed=0 兜底
	}
	if _, err := s.query.TxReceiptTab.WithContext(ctx).
		Where(s.query.TxReceiptTab.TxHash.Eq(txHash)).
		Updates(model.TxReceiptTab{Processed: 1}); err != nil {
		return err
	}
	logx.Infof("[scan] pay=%s CONFIRMED tx=%s amount=%s late=%v overpaid=%v → payment.confirmed",
		payID, txHash, amount, late, overpaid)
	return nil
}

func (s *Scanner) advanceCheckpoint(ctx context.Context, cp *model.ChainCheckpointTab, to int64) error {
	_, err := s.query.ChainCheckpointTab.WithContext(ctx).
		Where(s.query.ChainCheckpointTab.ChainID.Eq(cp.ChainID),
			s.query.ChainCheckpointTab.LastBlock.Eq(cp.LastBlock)).
		Updates(model.ChainCheckpointTab{LastBlock: to})
	return err
}
