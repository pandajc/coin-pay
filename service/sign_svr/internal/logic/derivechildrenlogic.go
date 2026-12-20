package logic

import (
	"context"
	"fmt"

	"coin-pay/service/sign_svr/internal/hdwallet"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type DeriveChildrenLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewDeriveChildrenLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeriveChildrenLogic {
	return &DeriveChildrenLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DeriveChildren 按父地址批量派生子地址：m/44'/60'/0'/0/{parent_index}/{0..count-1}。
// 确定性派生：同参数重复调用返回相同地址（wallet 侧重试安全）；
// 子私钥不落盘（签名时按需重派生）。
func (l *DeriveChildrenLogic) DeriveChildren(in *sign.DeriveChildrenReq) (*sign.DeriveChildrenResp, error) {
	if in.Count <= 0 || in.Count > 1000 {
		return nil, status.Errorf(codes.InvalidArgument, "count out of range (1~1000): %d", in.Count)
	}
	parent, err := l.svcCtx.Keys.GetParent(in.ParentAddr)
	if err != nil {
		if err == keystore.ErrNotFound {
			return nil, status.Errorf(codes.NotFound, "parent %s not generated here", in.ParentAddr)
		}
		return nil, status.Errorf(codes.Internal, "load parent entry: %v", err)
	}

	mnemonic, err := l.svcCtx.Keys.CurrentMnemonic()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load mnemonic: %v", err)
	}
	master, err := hdwallet.MasterKey(mnemonic)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "master key: %v", err)
	}

	resp := &sign.DeriveChildrenResp{Children: make([]*sign.ChildKey, 0, in.Count)}
	for k := 0; k < int(in.Count); k++ {
		key, err := hdwallet.DerivePath(master, hdwallet.ChildPath(parent.Index, uint32(k)))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "derive child %d/%d: %v", parent.Index, k, err)
		}
		addr, err := hdwallet.KeyAddress(key)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "child address: %v", err)
		}
		resp.Children = append(resp.Children, &sign.ChildKey{Addr: addr, DeriveIndex: int64(k)})
	}
	l.svcCtx.Keys.Audit("derive_children", fmt.Sprintf("parent:%s idx:%d", in.ParentAddr, parent.Index),
		fmt.Sprintf("count=%d", in.Count))
	l.Infof("derived %d children of %s (path_idx=%d)", in.Count, in.ParentAddr, parent.Index)
	return resp, nil
}
