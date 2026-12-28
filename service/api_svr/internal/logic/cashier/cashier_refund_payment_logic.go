// 收银台提交退款申请（支付页退款按钮直连）：支付页是唯一有钱包的端，
// 用户 EIP-712 签名即真实鉴权（恢复地址须为原支付钱包）；t 凭证仅防 pay_id 枚举。
// 商家归属由签名消息里的 merchant_id 与支付单比对保证，无需商家密钥在场
package cashier

import (
	"context"
	"fmt"

	coinhmac "coin-pay/common/hmac"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/refund"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type CashierRefundPaymentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

func NewCashierRefundPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *CashierRefundPaymentLogic {
	return &CashierRefundPaymentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *CashierRefundPaymentLogic) CashierRefundPayment(req *types.CashierRefundReq) (*types.RefundResp, error) {
	// 与查询同源的访问凭证（CashierSecret 未配置 = 不校验，本地开发友好）
	if secret := l.svcCtx.Config.CashierSecret; secret != "" {
		if req.Token == "" || !coinhmac.VerifyString(secret, req.PayId, req.Token) {
			return nil, fmt.Errorf("invalid cashier token")
		}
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
