package sweep

// 交易收发辅助：构造 1559 交易 → sign_svr 签名 → 广播 → 等收据
import (
	"context"
	"fmt"
	"math/big"
	"time"

	"coin-pay/service/sign_svr/sign_client"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// signAndSend 构造 1559 交易 → sign_svr 签名 → 广播 → 等收据（from 必须与 key_ref 私钥一致）
func (s *Sweeper) signAndSend(ctx context.Context, keyRef string, from, to common.Address, value *big.Int, data []byte) (string, *types.Receipt, error) {
	return s.signAndSendWithValue(ctx, keyRef, from, to, value, data)
}

func (s *Sweeper) signAndSendWithValue(ctx context.Context, keyRef string, from, to common.Address, value *big.Int, data []byte) (string, *types.Receipt, error) {
	c := s.chain
	chainID := new(big.Int).SetInt64(s.Svc.Config.Chain.ChainID)

	gasP, err := c.SuggestGas(ctx)
	if err != nil {
		return "", nil, err
	}
	gas, err := c.EstimateGas(ctx, from, &to, value, data)
	if err != nil {
		return "", nil, fmt.Errorf("estimate gas: %w", err)
	}
	nonce, err := c.PendingNonce(ctx, from)
	if err != nil {
		return "", nil, err
	}
	unsigned := types.NewTx(&types.DynamicFeeTx{
		ChainID:   chainID,
		Nonce:     nonce,
		GasTipCap: gasP.TipCap,
		GasFeeCap: gasP.FeeCap,
		Gas:       gas,
		To:        &to,
		Value:     value,
		Data:      data,
	})
	raw, err := unsigned.MarshalBinary()
	if err != nil {
		return "", nil, err
	}
	resp, err := s.signer.SignRawTx(ctx, &sign_client.SignRawTxReq{
		ChainId:    chainID.Int64(),
		KeyRef:     keyRef,
		UnsignedTx: raw,
	})
	if err != nil {
		return "", nil, fmt.Errorf("sign via sign_svr (%s): %w", keyRef, err)
	}
	txHash, err := c.SendRawSignedTx(ctx, resp.SignedTx)
	if err != nil {
		return "", nil, err
	}
	rcpt, err := c.WaitMined(ctx, txHash, 60*time.Second)
	if err != nil {
		return txHash, nil, err
	}
	// revert 的交易不能当成功处理（直转 revert = 余额已在前次归集转走，
	// 再标 CONFIRMED 会让 wallet_svr 记幽灵 SWEEP 分录）
	if rcpt.Status == types.ReceiptStatusFailed {
		return txHash, rcpt, fmt.Errorf("tx %s reverted (status=0)", txHash)
	}
	return txHash, rcpt, nil
}
