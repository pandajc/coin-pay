package logic

import (
	"context"

	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SignRawTxLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewSignRawTxLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SignRawTxLogic {
	return &SignRawTxLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 签名原始交易
func (l *SignRawTxLogic) SignRawTx(in *sign.SignRawTxReq) (*sign.SignRawTxResp, error) {
	return nil, status.Errorf(codes.Unimplemented, "sign_svr: LevelDB 私钥库未初始化（td_v3 §6.3 TODO）")
}
