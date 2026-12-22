package logic

import (
	"context"

	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SignBatchLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSignBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SignBatchLogic {
	return &SignBatchLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// SignBatch 批量签名：逐笔复用 SignRawTx 路径；单笔失败即整批失败
// （调用方按条拆开重试即可，签名无副作用可安全重放）
func (l *SignBatchLogic) SignBatch(in *sign.SignBatchReq) (*sign.SignBatchResp, error) {
	if len(in.Items) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "empty items")
	}
	raw := NewSignRawTxLogic(l.ctx, l.svcCtx)
	resp := &sign.SignBatchResp{Items: make([]*sign.SignRawTxResp, 0, len(in.Items))}
	for i, item := range in.Items {
		out, err := raw.SignRawTx(item)
		if err != nil {
			return nil, status.Errorf(codes.Code(status.Code(err)), "item %d: %v", i, err)
		}
		resp.Items = append(resp.Items, out)
	}
	return resp, nil
}
