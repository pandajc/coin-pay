// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package logic

import (
	"context"

	"coin-pay/service/order_svr/internal/deps"
	"coin-pay/service/order_svr/internal/svc"
	"coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
)

type GetPaymentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

// 按 pay_id 查询支付单
func NewGetPaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *GetPaymentLogic {
	return &GetPaymentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

func (l *GetPaymentLogic) GetPayment(in *order.GetPaymentReq) (*order.GetPaymentResp, error) {
	p, err := l.deps.Query.PaymentsTab.WithContext(l.ctx).
		Where(l.deps.Query.PaymentsTab.PayID.Eq(in.PayId)).
		First()
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, fmtNotFoundError()
		}
		return nil, err
	}

	return &order.GetPaymentResp{
		PayId:           p.PayID,
		MerchantId:      p.MerchantID,
		MerchantOrderNo: p.MerchantOrderNo,
		Status:          p.Status,
		ExpectedAmount:  p.ExpectedAmount,
		PaidAmount:      p.PaidAmount,
		DepositAddr:     p.DepositAddr,
		AddressId:       p.AddressID,
		ChainId:         p.ChainID,
		TokenAddr:       p.TokenAddr,
		TxHash:          derefStr(p.TxHash),
		LateFlag:        p.LateFlag == 1,
		OverpaidFlag:    p.OverpaidFlag == 1,
		ExpireAt:        fmtTimePtr(p.ExpireAt),
		ConfirmedAt:     fmtTimePtr(p.ConfirmedAt),
	}, nil
}
