import { defineChain } from "viem";
import { getDefaultConfig } from "@rainbow-me/rainbowkit";
import { http } from "wagmi";
import { CHAIN_RPC_URL, PAY_CHAIN_ID, WC_PROJECT_ID } from "./config";

// 本地 anvil 链（链 ID 与 chain_svr 配置一致；钱包扩展首次连接时会提示添加该网络）
export const payChain = defineChain({
  id: PAY_CHAIN_ID,
  name: "Anvil",
  nativeCurrency: { name: "Ether", symbol: "ETH", decimals: 18 },
  rpcUrls: { default: { http: [CHAIN_RPC_URL] } },
  testnet: true,
});

// RainbowKit 默认装配 injected / WalletConnect / Coinbase 等连接器
// transports 固定走本地 RPC，收银台自身的余额/回执读取不依赖钱包扩展
export const wagmiConfig = getDefaultConfig({
  appName: "Coin-Pay Checkout",
  projectId: WC_PROJECT_ID,
  chains: [payChain],
  transports: { [payChain.id]: http(CHAIN_RPC_URL) },
});
