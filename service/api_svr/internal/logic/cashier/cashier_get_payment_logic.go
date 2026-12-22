// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package cashier

import (
	"context"
	"fmt"

	coinhmac "coin-pay/common/hmac"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	order "coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type CashierGetPaymentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 收银台轮询支付状态（短期访问凭证，不带商户密钥）
func NewCashierGetPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *CashierGetPaymentLogic {
	return &CashierGetPaymentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *CashierGetPaymentLogic) CashierGetPayment(req *types.CashierGetPaymentReq) (resp *types.PaymentResp, err error) {
	// 短期访问凭证（td_v3 §10.2）：t = HEX(HMAC-SHA256(cashier_secret, pay_id))；secret 未配置 = 不校验
	if secret := l.svcCtx.Config.CashierSecret; secret != "" {
		if req.Token == "" || !coinhmac.VerifyString(secret, req.PayId, req.Token) {
			return nil, fmt.Errorf("invalid cashier token")
		}
	}
	p, err := l.deps.Order.GetPayment(l.ctx, &order.GetPaymentReq{PayId: req.PayId})
	if err != nil {
		return nil, err
	}
	return &types.PaymentResp{
		PayId:           p.PayId,
		Status:          p.Status,
		MerchantOrderNo: p.MerchantOrderNo,
		ExpectedAmount:  p.ExpectedAmount,
		PaidAmount:      p.PaidAmount,
		DepositAddr:     p.DepositAddr,
		Token:           p.TokenAddr,
		ChainId:         p.ChainId,
		ExpireAt:        p.ExpireAt,
	}, nil
}
