// 商家提交退款申请（晚付异常订单，供商家后台中转用户签名调用）：
//  1. HMAC ctx 取 merchant_id，与入参 merchant_id 及支付单归属三方比对
//  2. 用户 EIP-712 签名验签（签名者须为原支付钱包）+ 资格校验 + refund_tab 幂等落库
//  3. 链上退款由 chain_svr refund 执行器异步完成（PENDING→SENDING→CONFIRMED）
package payment

import (
	"context"
	"fmt"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/middleware"
	"coin-pay/service/api_svr/internal/refund"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type RefundPaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewRefundPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *RefundPaymentLogic {
	return &RefundPaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

func (l *RefundPaymentLogic) RefundPayment(req *types.MerchantRefundReq) (*types.RefundResp, error) {
	merchantID, ok := middleware.MerchantIDFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("unauthorized")
	}
	if req.MerchantId != merchantID {
		return nil, fmt.Errorf("merchant mismatch")
	}

	row, idempotent, err := refund.Apply(l.ctx, l.deps, &refund.ApplyInput{
		MerchantID:      req.MerchantId,
		MerchantOrderNo: req.MerchantOrderNo,
		PayID:           req.PayId,
		Payer:           req.Payer,
		Nonce:           req.Nonce,
		Timestamp:       req.Timestamp,
		CoinPayRefund:   req.CoinPayRefund,
		Signature:       req.Signature,
	})
	if err != nil {
		return nil, err
	}
	return refund.Resp(row, idempotent), nil
}
