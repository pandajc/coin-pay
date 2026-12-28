// 支付单查询视图组装：商家 GET /payments/{id} 与收银台 GET /cashier/payments/{id} 共用，
// 统一附带退款视图（refundable=晚付异常且地址未释放；refund_status=已申请的退款状态机）
package refund

import (
	"context"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/types"
	order "coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

func PaymentView(ctx context.Context, deps *deps.Deps, p *order.GetPaymentResp) *types.PaymentResp {
	view := &types.PaymentResp{
		PayId:           p.PayId,
		Status:          p.Status,
		MerchantId:      p.MerchantId,
		MerchantOrderNo: p.MerchantOrderNo,
		ExpectedAmount:  p.ExpectedAmount,
		PaidAmount:      p.PaidAmount,
		DepositAddr:     p.DepositAddr,
		Token:           p.TokenAddr,
		ChainId:         p.ChainId,
		ExpireAt:        p.ExpireAt,
	}
	refundable, status, err := State(ctx, deps.Repos, p.PayId)
	if err != nil {
		// 退款视图失败不拖垮支付查询（收银台主状态优先）
		logx.WithContext(ctx).Errorf("[refund] state %s: %v", p.PayId, err)
	}
	view.Refundable = refundable
	view.RefundStatus = status
	return view
}
