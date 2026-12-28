package logic

import (
	"context"
	"encoding/hex"
	"strings"

	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GetWalletAddressLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetWalletAddressLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetWalletAddressLogic {
	return &GetWalletAddressLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// 查询平台钱包地址（启动引导时不存在则生成）
func (l *GetWalletAddressLogic) GetWalletAddress(in *sign.GetWalletAddressReq) (*sign.GetWalletAddressResp, error) {
	ref := strings.TrimPrefix(in.KeyRef, "wallet:")
	if !validWalletRef(ref) {
		return nil, status.Errorf(codes.InvalidArgument,
			"bad key_ref %q (want wallet:sweep/fee/operator/cold/refund)", in.KeyRef)
	}
	imported := svc.WalletImportHex(ref) // .env / 环境变量注入，私钥不入 yaml
	rec, err := l.svcCtx.Keys.EnsureWallet(ref, hexToPriv(imported))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "ensure wallet: %v", err)
	}
	return &sign.GetWalletAddressResp{Addr: rec.Addr}, nil
}

func validWalletRef(ref string) bool {
	for _, r := range keystore.WalletRefs {
		if r == ref {
			return true
		}
	}
	return false
}

func hexToPriv(s string) []byte {
	b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
	if err != nil {
		return nil
	}
	return b
}
