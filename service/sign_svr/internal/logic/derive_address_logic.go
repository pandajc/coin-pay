package logic

import (
	"context"

	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DeriveAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeriveAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeriveAddressLogic {
	return &DeriveAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 派生收款地址（内存派生，不落盘私钥）
func (l *DeriveAddressLogic) DeriveAddress(in *sign.DeriveAddressReq) (*sign.DeriveAddressResp, error) {
	return nil, status.Errorf(codes.Unimplemented, "sign_svr: LevelDB 私钥库未初始化（td_v3 §6.3 TODO）")
}
