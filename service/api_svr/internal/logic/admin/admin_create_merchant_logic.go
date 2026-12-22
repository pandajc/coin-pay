// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package admin

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"coin-pay/common/dao/model"
	"coin-pay/service/api_svr/internal/deps"
	"coin-pay/service/api_svr/internal/svc"
	"coin-pay/service/api_svr/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type AdminCreateMerchantLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
}

// 注册商家：生成商户号/api_key/api_secret（secret 明文仅本次返回）
func NewAdminCreateMerchantLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *AdminCreateMerchantLogic {
	return &AdminCreateMerchantLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (l *AdminCreateMerchantLogic) AdminCreateMerchant(req *types.AdminCreateMerchantReq) (resp *types.AdminCreateMerchantResp, err error) {
	feeRate := req.FeeRate
	if feeRate == "" {
		feeRate = "0.005000"
	}
	riskLevel := req.RiskLevel
	if riskLevel <= 0 {
		riskLevel = 1
	}
	apiKey := "mk_" + randHex(16)
	apiSecret := "ms_" + randHex(24)

	secretEnc, sErr := l.deps.SecretBox.Encrypt(apiSecret)
	if sErr != nil {
		return nil, sErr
	}
	m := &model.MerchantTab{
		MerchantCode: "MC" + randHex(8),
		Name:         req.Name,
		APIKey:       apiKey,
		APISecretEnc: secretEnc, // AES-256-GCM 密文入库（td_v3 §4.4）
		CallbackURL:  req.CallbackUrl,
		FeeRate:      feeRate,
		PayoutAddr:   req.PayoutAddr,
		Status:       1,
		RiskLevel:    int16(riskLevel),
	}
	if err := l.deps.Query.MerchantTab.WithContext(l.ctx).Create(m); err != nil {
		return nil, err
	}

	return &types.AdminCreateMerchantResp{
		MerchantId:   m.ID,
		MerchantCode: m.MerchantCode,
		ApiKey:       apiKey,
		ApiSecret:    apiSecret,
	}, nil
}
