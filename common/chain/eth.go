// Package chain EVM RPC 客户端封装（go-ethereum），chain_svr / wallet_svr 共用。
// 后续在此扩展：按块拉日志、balanceOf、发送签名交易等（td_v3 §4.2/§4.7）。
package chain

import (
	"context"

	"github.com/ethereum/go-ethereum/ethclient"
)

// Dial 连接 EVM RPC 节点
func Dial(ctx context.Context, rpcURL string) (*ethclient.Client, error) {
	return ethclient.DialContext(ctx, rpcURL)
}
