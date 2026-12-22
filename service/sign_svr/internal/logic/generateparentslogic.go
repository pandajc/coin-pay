package logic

import (
	"context"
	"fmt"
	"strconv"

	"coin-pay/service/sign_svr/internal/hdwallet"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type GenerateParentsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGenerateParentsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GenerateParentsLogic {
	return &GenerateParentsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GenerateParents 批量生成父地址：助记词（首次自动生成并加密落库）→
// BIP44 m/44'/60'/0'/0/{index} 逐个派生，index 全局单调递增。
// 私钥只在内存中短暂存在，LevelDB 只存助记词密文与 addr→index 反查表。
func (l *GenerateParentsLogic) GenerateParents(in *sign.GenerateParentsReq) (*sign.GenerateParentsResp, error) {
	if in.Count <= 0 || in.Count > 100 {
		return nil, status.Errorf(codes.InvalidArgument, "count out of range (1~100): %d", in.Count)
	}
	if in.ChainId <= 0 {
		return nil, status.Errorf(codes.InvalidArgument, "invalid chain_id: %d", in.ChainId)
	}

	// 多种子自动轮换：派生地址数达阈值 → 新种子（旧种子保留用于旧地址补签）
	if l.svcCtx.Keys.ShouldRotate(l.svcCtx.Config.SeedMaxAddresses) {
		if _, err := l.svcCtx.Keys.RotateSeed(); err != nil {
			return nil, status.Errorf(codes.Internal, "rotate seed: %v", err)
		}
	}
	seedSeq, mnemonic, err := l.svcCtx.Keys.CurrentMnemonicWithSeq()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "load mnemonic: %v", err)
	}
	master, err := hdwallet.MasterKey(mnemonic)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "master key: %v", err)
	}

	resp := &sign.GenerateParentsResp{Parents: make([]*sign.ParentKey, 0, in.Count)}
	for i := 0; i < int(in.Count); i++ {
		index := l.svcCtx.Keys.NextParentIndex()
		key, err := hdwallet.DerivePath(master, hdwallet.ParentPath(index))
		if err != nil {
			return nil, status.Errorf(codes.Internal, "derive parent %d: %v", index, err)
		}
		addr, err := hdwallet.KeyAddress(key)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "parent address: %v", err)
		}
		if err := l.svcCtx.Keys.PutParent(&keystore.ParentEntry{Addr: addr, Index: index, ChainID: in.ChainId, SeedSeq: seedSeq}); err != nil {
			return nil, status.Errorf(codes.Internal, "store parent entry: %v", err)
		}
		resp.Parents = append(resp.Parents, &sign.ParentKey{ParentAddr: addr, Seq: int64(index)})
		l.svcCtx.Keys.Audit("generate_parent", fmt.Sprintf("chain:%d", in.ChainId), addr+" path_idx="+strconv.FormatUint(uint64(index), 10))
		l.Infof("parent #%d generated: %s (chain=%d)", index, addr, in.ChainId)
	}
	return resp, nil
}
