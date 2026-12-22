// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/middleware"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"
	order "coin-pay/service/order_svr/order"

	"github.com/zeromicro/go-zero/core/logx"
)

type CreatePaymentLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 商家创建支付单（HMAC 验签，幂等）
func NewCreatePaymentLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *CreatePaymentLogic {
	return &CreatePaymentLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func (l *CreatePaymentLogic) CreatePayment(req *types.CreatePaymentReq) (resp *types.CreatePaymentResp, err error) {
	merchantID, ok := middleware.MerchantIDFromCtx(l.ctx)
	if !ok {
		return nil, fmt.Errorf("unauthorized")
	}

	// 幂等键：SHA256(merchant_id:merchant_order_no)，单字段唯一（td_v3 §5.13）
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", merchantID, req.MerchantOrderNo)))
	idemKey := hex.EncodeToString(sum[:])

	// TODO: token 符号 → token_addr 的映射表（部署配置），当前直接透传符号占位
	rpcResp, err := l.deps.Order.CreatePayment(l.ctx, &order.CreatePaymentReq{
		MerchantId:       merchantID,
		MerchantOrderNo:  req.MerchantOrderNo,
		IdemKey:          idemKey,
		ChainId:          req.ChainId,
		TokenAddr:        req.Token,
		Amount:           req.Amount,
		Description:      req.Description,
		RedirectUrl:      req.RedirectUrl,
		PayWindowMinutes: 30,
	})
	if err != nil {
		return nil, err
	}

	return &types.CreatePaymentResp{
		PayId:          rpcResp.PayId,
		DepositAddr:    rpcResp.DepositAddr,
		ChainId:        req.ChainId,
		Token:          req.Token,
		ExpectedAmount: rpcResp.ExpectedAmount,
		ExpireAt:       rpcResp.ExpireAt,
		CashierUrl:     fmt.Sprintf("http://localhost:8088/?pay_id=%s", rpcResp.PayId),
	}, nil
}
