package logic

import (
	"context"

	"coin-pay/service/wallet_svr/internal/deps"
	"coin-pay/service/wallet_svr/internal/svc"
	"coin-pay/service/wallet_svr/wallet"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// 代币元数据：ListTokens（收银台 token 列表）。

type ListTokensLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	deps   *deps.Deps
	logx.Logger
}

func NewListTokensLogic(ctx context.Context, svcCtx *svc.ServiceContext, deps *deps.Deps) *ListTokensLogic {
	return &ListTokensLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		deps:   deps,
		Logger: logx.WithContext(ctx),
	}
}

// ListTokens 支付代币元数据列表（收银台 token 列表；enabled 的）
func (l *ListTokensLogic) ListTokens(in *wallet.ListTokensReq) (*wallet.ListTokensResp, error) {
	q := l.deps.Query
	rows, err := q.TokenMetaTab.WithContext(l.ctx).
		Where(q.TokenMetaTab.Enabled.Eq(1)).
		Order(q.TokenMetaTab.ID).
		Find()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "list tokens: %v", err)
	}
	resp := &wallet.ListTokensResp{Tokens: make([]*wallet.TokenMeta, 0, len(rows))}
	for _, r := range rows {
		if in.ChainId > 0 && r.ChainID != in.ChainId {
			continue
		}
		resp.Tokens = append(resp.Tokens, &wallet.TokenMeta{
			Symbol: r.Symbol, Name: r.Name, TokenAddr: r.TokenAddr,
			Decimals: r.Decimals, ChainId: r.ChainID,
		})
	}
	return resp, nil
}
