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

// 批量签名
func (l *SignBatchLogic) SignBatch(in *sign.SignBatchReq) (*sign.SignBatchResp, error) {
	return nil, status.Errorf(codes.Unimplemented, "sign_svr: LevelDB 私钥库未初始化（td_v3 §6.3 TODO）")
}
