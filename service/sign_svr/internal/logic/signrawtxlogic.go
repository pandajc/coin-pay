package logic

import (
	"context"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"coin-pay/service/sign_svr/internal/hdwallet"
	"coin-pay/service/sign_svr/internal/keystore"
	"coin-pay/service/sign_svr/internal/svc"
	"coin-pay/service/sign_svr/sign"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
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

// SignRawTx 签名原始交易。
// key_ref 语义：
//   - child:{parent_addr}/{child_index} —— 收款子地址：助记词按需派生子私钥
//     （m/44'/60'/0'/0/{parent_index}/{child_index}）→ 签名 → 即毁
//   - wallet:sweep / wallet:fee / wallet:cold —— 平台钱包，P1 归集/结算接入时引导生成
func (l *SignRawTxLogic) SignRawTx(in *sign.SignRawTxReq) (*sign.SignRawTxResp, error) {
	if len(in.UnsignedTx) == 0 {
		return nil, status.Errorf(codes.InvalidArgument, "empty unsigned_tx")
	}
	ref := in.KeyRef
	switch {
	case strings.HasPrefix(ref, "child:"):
		return l.signForChild(in, ref)
	case strings.HasPrefix(ref, "wallet:"):
		return l.signForPlatformWallet(in, strings.TrimPrefix(ref, "wallet:"))
	default:
		return nil, status.Errorf(codes.InvalidArgument,
			"bad key_ref %q (want child:{parent_addr}/{index} or wallet:*)", ref)
	}
}

// signForPlatformWallet 平台钱包签名（sweep/fee/operator/cold；私钥按需解密即用即毁）
func (l *SignRawTxLogic) signForPlatformWallet(in *sign.SignRawTxReq, ref string) (*sign.SignRawTxResp, error) {
	rec, err := l.svcCtx.Keys.GetWallet(ref)
	if err != nil {
		if err == keystore.ErrNotFound {
			return nil, status.Errorf(codes.NotFound, "platform wallet %s not bootstrapped", ref)
		}
		return nil, status.Errorf(codes.Internal, "load wallet: %v", err)
	}
	priv, err := crypto.ToECDSA(rec.Priv)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "restore wallet key: %v", err)
	}

	var tx types.Transaction
	if err := tx.UnmarshalBinary(in.UnsignedTx); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode unsigned tx: %v", err)
	}
	signer := types.LatestSignerForChainID(new(big.Int).SetInt64(in.ChainId))
	signed, err := types.SignTx(&tx, signer, priv)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "sign tx: %v", err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode signed tx: %v", err)
	}

	l.svcCtx.Keys.Audit("sign_wallet", "wallet:"+ref,
		fmt.Sprintf("addr=%s chain=%d tx=%s", rec.Addr, in.ChainId, signed.Hash().Hex()))
	l.Infof("signed via wallet:%s (%s, chain=%d, tx=%s)", ref, rec.Addr, in.ChainId, signed.Hash().Hex())
	return &sign.SignRawTxResp{SignedTx: raw, TxHash: signed.Hash().Hex()}, nil
}

func (l *SignRawTxLogic) signForChild(in *sign.SignRawTxReq, ref string) (*sign.SignRawTxResp, error) {
	rest := strings.TrimPrefix(ref, "child:")
	addr, idxStr, found := strings.Cut(rest, "/")
	if !found || addr == "" {
		return nil, status.Errorf(codes.InvalidArgument, "bad child key_ref %q (want child:{addr}/{index})", ref)
	}
	idx64, err := strconv.ParseInt(idxStr, 10, 32)
	if err != nil || idx64 < 0 || idx64 > 0x7fffffff {
		return nil, status.Errorf(codes.InvalidArgument, "bad child_index %q", idxStr)
	}

	// 父地址 → BIP44 index 反查（wallet_svr 持有的映射就是这里登记的）
	parent, err := l.svcCtx.Keys.GetParent(addr)
	if err != nil {
		if err == keystore.ErrNotFound {
			l.svcCtx.Keys.Audit("sign_deny", ref, "parent not found")
			return nil, status.Errorf(codes.NotFound, "parent key %s not found", addr)
		}
		return nil, status.Errorf(codes.Internal, "load parent entry: %v", err)
	}

	// 子私钥按需派生（内存即用即毁，不落盘不打日志）；按父地址登记的种子派生（轮换兼容）
	mnemonic, err := l.svcCtx.Keys.MnemonicBySeq(parent.SeedSeq)
	if err != nil {
		// 旧数据无 seed_seq（SeedSeq=0）→ 当前种子
		if parent.SeedSeq != 0 {
			return nil, status.Errorf(codes.Internal, "load seed %d: %v", parent.SeedSeq, err)
		}
		if mnemonic, err = l.svcCtx.Keys.CurrentMnemonic(); err != nil {
			return nil, status.Errorf(codes.Internal, "load mnemonic: %v", err)
		}
	}
	master, err := hdwallet.MasterKey(mnemonic)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "master key: %v", err)
	}
	childKey, err := hdwallet.DerivePath(master, hdwallet.ChildPath(parent.Index, uint32(idx64)))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "derive child key: %v", err)
	}
	child, err := ecdsaFromBip32(childKey)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "child privkey: %v", err)
	}

	var tx types.Transaction
	if err := tx.UnmarshalBinary(in.UnsignedTx); err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "decode unsigned tx: %v", err)
	}
	signer := types.LatestSignerForChainID(new(big.Int).SetInt64(in.ChainId))
	signed, err := types.SignTx(&tx, signer, child)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "sign tx: %v", err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return nil, status.Errorf(codes.Internal, "encode signed tx: %v", err)
	}

	l.svcCtx.Keys.Audit("sign_child", ref,
		fmt.Sprintf("parent=%s path_idx=%d chain=%d tx=%s", addr, parent.Index, in.ChainId, signed.Hash().Hex()))
	l.Infof("signed via %s (path_idx=%d, child_index=%d, chain=%d, tx=%s)",
		addr, parent.Index, idx64, in.ChainId, signed.Hash().Hex())

	return &sign.SignRawTxResp{SignedTx: raw, TxHash: signed.Hash().Hex()}, nil
}
