// Package refund 晚付异常订单退款域（td_v3 §退款）：
// 申请受理（EIP-712 验签 + 资格校验 + 幂等落库）与退款视图查询。
//
// 场景：用户在订单 CLOSED（扫链缓冲已过）后付款 → 扫链落 ORDER_CLOSED 回执（review_flag=1，
// 不回调商家）→ 资金滞留在已关订单的充值地址上。地址释放前（复用冷却期），原支付钱包
// 用户可发起退款；chain_svr refund 执行器从固定退款钱包 wallet:refund 原路退回，扫链确认。
//
// 资格口径（State 与 Apply 共用，退款按钮展示与受理校验同源）：
//  1. 支付单 status=CLOSED（晚付场景：EXPIRED 缓冲期内付款会复活订单，不属退款）
//  2. 存在 ORDER_CLOSED 回执（tx_receipt_tab，review_flag=1）
//  3. 充值地址未释放：address_pool_tab 仍绑定本单且 status != FREE
//
// 验签链（Apply）：
//  HMAC 商家口：HMAC 商家 == 签名 merchant_id == 支付单 merchant_id == 订单号一致
//  收银台口：签名 merchant_id == 支付单 merchant_id == 订单号一致（商家由签名绑定，无 HMAC）
//  公共：恢复出的签名者 == 回执 from_addr（原支付者）== 入参 payer；nonce/timestamp 防重放
package refund

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"coin-pay/common/consts"
	"coin-pay/common/dao/model"
	"coin-pay/common/dao/repo"
	"coin-pay/common/eip712"
	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/types"

	"github.com/ethereum/go-ethereum/common"
	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

// Resp 退款单 → API 响应（两个入口 logic 共用）
func Resp(row *model.RefundTab, idempotent bool) *types.RefundResp {
	return &types.RefundResp{
		RefundNo:   row.RefundNo,
		PayId:      row.PayID,
		Status:     row.Status,
		Amount:     row.Amount,
		Payer:      row.PayerAddr,
		Idempotent: idempotent,
	}
}

// State 支付单退款视图：refundable（可发起退款，支付页据此展示按钮）+ 已申请状态
func State(ctx context.Context, repos *repo.Repos, payID string) (refundable bool, status string, err error) {
	p, err := repos.Payment.GetByPayID(ctx, payID)
	if err != nil {
		return false, "", err
	}

	// 已有申请：不再看地址是否释放（受理后退款由平台钱包执行，释放不影响兑付）
	existing, err := repos.Refund.GetByPayID(ctx, payID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, "", err
	}
	if existing != nil {
		return false, existing.Status, nil
	}

	ok, err := eligible(ctx, repos, p)
	if err != nil {
		return false, "", err
	}
	return ok, "", nil
}

// eligible 资格三条件（见包注释）；不满足返回 false（非错误，查询场景需要）
func eligible(ctx context.Context, repos *repo.Repos, p *model.PaymentsTab) (bool, error) {
	if p.Status != consts.PayStatusClosed {
		return false, nil
	}
	if _, err := repos.Receipt.FindLateClosedByPayID(ctx, p.PayID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	pool, err := repos.Address.GetByID(ctx, p.AddressID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	// 释放动作会清 bound_pay_id 并置 FREE（repo Release/ReleaseExpired）；
	// 未释放（BOUND 冷却等待/SWEEPED）期间都可展示退款按钮
	return pool.BoundPayID == p.PayID && pool.Status != consts.AddrFree, nil
}

// ApplyInput 两个入口（HMAC 商家口 / 收银台口）共用的退款申请参数
type ApplyInput struct {
	MerchantID      int64
	MerchantOrderNo string
	PayID           string
	Payer           string
	Nonce           string // uint256 十进制
	Timestamp       int64  // unix 秒
	CoinPayRefund   bool
	Signature       string
}

// Apply 受理退款申请：验签 + 资格校验 + 幂等落库（PENDING）。
// 返回 (退款单, 是否幂等命中已有申请, error)。链上执行由 chain_svr refund 执行器异步完成。
func Apply(ctx context.Context, deps *deps.Deps, in *ApplyInput) (*model.RefundTab, bool, error) {
	nonce, ok := new(big.Int).SetString(in.Nonce, 10)
	if !ok || nonce.Sign() < 0 {
		return nil, false, fmt.Errorf("invalid nonce (uint256 decimal)")
	}

	p, err := deps.Repos.Payment.GetByPayID(ctx, in.PayID)
	if err != nil {
		return nil, false, fmt.Errorf("payment not found")
	}
	// 签名消息里的商家/订单号必须与支付单一致（防跨单重放）；HMAC 商家归属在 logic 层已比对
	if in.MerchantID != p.MerchantID {
		return nil, false, fmt.Errorf("merchant mismatch")
	}
	if in.MerchantOrderNo != p.MerchantOrderNo {
		return nil, false, fmt.Errorf("merchant order no mismatch")
	}

	// 幂等预检：已有申请直接返回（重复提交/重试安全）
	existing, err := deps.Repos.Refund.GetByPayID(ctx, in.PayID)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, err
	}
	if existing != nil {
		return existing, true, nil
	}

	// 资格校验（与展示口径同源；此处不满足是明确拒绝）
	switch ok, eErr := eligible(ctx, deps.Repos, p); {
	case eErr != nil:
		return nil, false, eErr
	case !ok:
		return nil, false, fmt.Errorf("refund not available: status=%s（仅晚付异常：CLOSED + ORDER_CLOSED 回执 + 地址未释放）", p.Status)
	}

	// 签名新鲜度
	if in.Timestamp <= 0 ||
		time.Now().Unix()-in.Timestamp > eip712.SigMaxAgeSec ||
		in.Timestamp-time.Now().Unix() > eip712.SigMaxAgeSec {
		return nil, false, fmt.Errorf("signature timestamp out of window (±%ds)", eip712.SigMaxAgeSec)
	}
	if !in.CoinPayRefund {
		return nil, false, fmt.Errorf("coin_pay_refund must be true")
	}

	// 验签：恢复签名者，与原支付者（ORDER_CLOSED 回执 from_addr）比对
	receipt, err := deps.Repos.Receipt.FindLateClosedByPayID(ctx, p.PayID)
	if err != nil {
		return nil, false, fmt.Errorf("late-payment receipt not found")
	}
	payer := common.HexToAddress(in.Payer)
	if payer != common.HexToAddress(receipt.FromAddr) {
		return nil, false, fmt.Errorf("payer is not the original payment sender")
	}
	msg := &eip712.RefundMessage{
		MerchantID:      in.MerchantID,
		MerchantOrderNo: in.MerchantOrderNo,
		PayID:           in.PayID,
		Payer:           payer,
		Nonce:           nonce,
		Timestamp:       in.Timestamp,
		CoinPayRefund:   in.CoinPayRefund,
	}
	recovered, err := eip712.RecoverRefundSigner(p.ChainID, msg, strings.TrimSpace(in.Signature))
	if err != nil {
		return nil, false, fmt.Errorf("invalid signature: %v", err)
	}
	if recovered != payer {
		return nil, false, fmt.Errorf("signature signer %s != payer %s", recovered.Hex(), payer.Hex())
	}

	// 幂等落库：uk pay_id 冲突=并发重复申请返回已有单；uk (merchant_id,nonce) 冲突=签名重放
	row := &model.RefundTab{
		RefundNo:        consts.RefundNoPrefix + p.PayID,
		PayID:           p.PayID,
		MerchantID:      p.MerchantID,
		MerchantOrderNo: p.MerchantOrderNo,
		ChainID:         p.ChainID,
		TokenAddr:       p.TokenAddr,
		Amount:          receipt.Amount, // 退款额=晚付实付（回执定死，签名不含金额字段）
		PayerAddr:       payer.Hex(),
		TxHash:          receipt.TxHash,
		Nonce:           nonce.String(),
		Signature:       strings.TrimSpace(in.Signature),
		Status:          consts.RefundPending,
	}
	saved, created, err := deps.Repos.Refund.CreateOrGet(ctx, row)
	if err != nil {
		return nil, false, fmt.Errorf("create refund: %v", err)
	}
	if created {
		logx.Infof("[refund] 受理: refund=%s pay=%s merchant=%d payer=%s amount=%s status=PENDING",
			saved.RefundNo, saved.PayID, saved.MerchantID, saved.PayerAddr, saved.Amount)
	}
	return saved, !created, nil
}
