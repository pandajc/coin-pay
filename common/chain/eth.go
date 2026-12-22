// Package chain EVM RPC 客户端封装（go-ethereum），wallet_svr 扫链/归集共用。
// td_v3 §4.2（扫链）§4.6/4.7（加油/归集）：日志拉取、余额、构造广播签名交易、等待收据。
package chain

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

// ERC20 Transfer 事件 topic0
var TransferTopic = crypto.Keccak256Hash([]byte("Transfer(address,address,uint256)"))

// Client EVM RPC 客户端（ethclient 是并发安全的，可长连复用）
type Client struct {
	ec *ethclient.Client
}

// Dial 连接 EVM RPC 节点（懒连接：节点不可用时构造不报错，调用时才失败）
func Dial(ctx context.Context, rpcURL string) (*Client, error) {
	ec, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return nil, fmt.Errorf("chain: dial %s: %w", rpcURL, err)
	}
	return &Client{ec: ec}, nil
}

// Close 断开
func (c *Client) Close() { c.ec.Close() }

// ChainID 查询链 ID
func (c *Client) ChainID(ctx context.Context) (*big.Int, error) {
	return c.ec.ChainID(ctx)
}

// LatestBlock 最新块高
func (c *Client) LatestBlock(ctx context.Context) (uint64, error) {
	h, err := c.ec.HeaderByNumber(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("chain: latest header: %w", err)
	}
	return h.Number.Uint64(), nil
}

// FilterTransferLogs 拉取 [fromBlock, toBlock] 区间内指定 ERC20 合约的 Transfer 日志
func (c *Client) FilterTransferLogs(ctx context.Context, tokenAddrs []common.Address, fromBlock, toBlock uint64) ([]types.Log, error) {
	if len(tokenAddrs) == 0 {
		return nil, nil
	}
	q := ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(fromBlock),
		ToBlock:   new(big.Int).SetUint64(toBlock),
		Addresses: tokenAddrs,
		Topics:    [][]common.Hash{{TransferTopic}},
	}
	logs, err := c.ec.FilterLogs(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("chain: filter logs [%d,%d]: %w", fromBlock, toBlock, err)
	}
	return logs, nil
}

// ParseTransferLog 解析 Transfer 日志（topic1=from, topic2=to, data=amount）
func ParseTransferLog(l types.Log) (from, to common.Address, amount *big.Int, err error) {
	if len(l.Topics) < 3 {
		return from, to, nil, errors.New("chain: transfer log topics < 3")
	}
	from = common.BytesToAddress(l.Topics[1].Bytes())
	to = common.BytesToAddress(l.Topics[2].Bytes())
	if len(l.Data) != 32 {
		return from, to, nil, fmt.Errorf("chain: transfer data len %d != 32", len(l.Data))
	}
	amount = new(big.Int).SetBytes(l.Data)
	return from, to, amount, nil
}

// TokenBalance ERC20 balanceOf（不解析字符串格式，调用方按 18 位处理）
func (c *Client) TokenBalance(ctx context.Context, token, owner common.Address) (*big.Int, error) {
	data, err := c.ec.CallContract(ctx, ethereum.CallMsg{
		To: &token,
		Data: append(crypto.Keccak256([]byte("balanceOf(address)"))[:4],
			common.LeftPadBytes(owner[:], 32)...), // selector + owner 左填充 32B
	}, nil)
	if err != nil {
		return nil, fmt.Errorf("chain: balanceOf: %w", err)
	}
	if len(data) != 32 {
		return nil, fmt.Errorf("chain: balanceOf ret len %d", len(data))
	}
	return new(big.Int).SetBytes(data), nil
}

// NativeBalance 原生币余额
func (c *Client) NativeBalance(ctx context.Context, addr common.Address) (*big.Int, error) {
	return c.ec.BalanceAt(ctx, addr, nil)
}

// PendingNonce 下一个交易序号
func (c *Client) PendingNonce(ctx context.Context, addr common.Address) (uint64, error) {
	return c.ec.PendingNonceAt(ctx, addr)
}

// SignAndSend 的 gas 参数
type GasParams struct {
	TipCap *big.Int // 优先费
	FeeCap *big.Int // 最高费（= tip + baseFee×2 保险系数）
}

// SuggestGas 拉取当前建议 gas 价（1559）
func (c *Client) SuggestGas(ctx context.Context) (*GasParams, error) {
	tip, err := c.ec.SuggestGasTipCap(ctx)
	if err != nil {
		return nil, fmt.Errorf("chain: gas tip: %w", err)
	}
	header, err := c.ec.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("chain: header: %w", err)
	}
	base := header.BaseFee
	if base == nil {
		base = big.NewInt(1_000_000_000)
	}
	double := new(big.Int).Mul(base, big.NewInt(2))
	feeCap := new(big.Int).Add(tip, double)
	return &GasParams{TipCap: tip, FeeCap: feeCap}, nil
}

// EstimateGas 估算 gas 上限
func (c *Client) EstimateGas(ctx context.Context, from common.Address, to *common.Address, value *big.Int, data []byte) (uint64, error) {
	return c.ec.EstimateGas(ctx, ethereum.CallMsg{From: from, To: to, Value: value, Data: data})
}

// SendRawSignedTx 广播已签名交易（RLP），返回交易哈希
func (c *Client) SendRawSignedTx(ctx context.Context, signedRLP []byte) (string, error) {
	tx := new(types.Transaction)
	if err := tx.UnmarshalBinary(signedRLP); err != nil {
		return "", fmt.Errorf("chain: decode signed tx: %w", err)
	}
	if err := c.ec.SendTransaction(ctx, tx); err != nil {
		return "", fmt.Errorf("chain: send tx: %w", err)
	}
	return tx.Hash().Hex(), nil
}

// WaitMined 轮询等待交易收据（超时/失败返回 error；status=0 返回失败错误）
func (c *Client) WaitMined(ctx context.Context, txHashHex string, timeout time.Duration) (*types.Receipt, error) {
	hash := common.HexToHash(txHashHex)
	deadline := time.Now().Add(timeout)
	for {
		ctxTo, cancel := context.WithTimeout(ctx, 5*time.Second)
		rcpt, err := c.ec.TransactionReceipt(ctxTo, hash)
		cancel()
		if err == nil && rcpt != nil {
			if rcpt.Status == 0 {
				return rcpt, fmt.Errorf("chain: tx %s reverted (block %d)", txHashHex, rcpt.BlockNumber)
			}
			return rcpt, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("chain: wait tx %s timeout after %v", txHashHex, timeout)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// WeiToDecimal18 18 位 wei 整数 → 人类可读 decimal 字符串（与 NUMERIC(36,18) 列口径一致）
func WeiToDecimal18(wei *big.Int) string {
	base := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	q, r := new(big.Int).QuoRem(wei, base, new(big.Int))
	if r.Sign() == 0 {
		return q.String() + ".000000000000000000"
	}
	frac := r.String()
	for len(frac) < 18 { // 补齐 18 位小数（r < base 恒成立）
		frac = "0" + frac
	}
	return q.String() + "." + frac
}

// Decimal18ToWei 人类可读 decimal 字符串（如 "12.5"）→ wei（18 位；超过 18 位小数报错）
func Decimal18ToWei(s string) (*big.Int, error) {
	neg := false
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	intPart, fracPart := s, ""
	if i := indexDot(s); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}
	if len(fracPart) > 18 {
		return nil, fmt.Errorf("chain: decimal %q has >18 fractional digits", s)
	}
	for len(fracPart) < 18 {
		fracPart += "0"
	}
	if intPart == "" {
		intPart = "0"
	}
	ip, ok := new(big.Int).SetString(intPart, 10)
	if !ok {
		return nil, fmt.Errorf("chain: bad integer part %q", s)
	}
	fp, ok := new(big.Int).SetString(fracPart, 10)
	if !ok {
		return nil, fmt.Errorf("chain: bad fraction part %q", s)
	}
	base := new(big.Int).Exp(big.NewInt(10), big.NewInt(18), nil)
	wei := new(big.Int).Add(new(big.Int).Mul(ip, base), fp)
	if neg {
		wei.Neg(wei)
	}
	return wei, nil
}

func indexDot(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}

// CallContract 只读合约调用（eth_call）
func (c *Client) CallContract(ctx context.Context, to common.Address, data []byte) ([]byte, error) {
	return c.ec.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
}
