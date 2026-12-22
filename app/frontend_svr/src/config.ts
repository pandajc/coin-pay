// 运行时配置：构建期可通过 Vite 环境变量覆盖（VITE_API_BASE / VITE_CHAIN_RPC_URL / VITE_WC_PROJECT_ID）
// API_BASE 为空 = 同源相对路径（vite dev 代理 / nginx 反代 /api 到 api_svr）
export const API_BASE: string = import.meta.env.VITE_API_BASE ?? "";

// EVM 链连接：本地 anvil（docker compose 映射宿主 8546；浏览器钱包扩展按此地址添加网络）
export const CHAIN_RPC_URL: string =
  import.meta.env.VITE_CHAIN_RPC_URL ?? "http://127.0.0.1:8546";

// 链 ID：与 chain_svr/order_svr 的 ChainID 一致
export const PAY_CHAIN_ID = 31337;

// WalletConnect Cloud projectId：本地浏览器扩展钱包（injected）支付不依赖它；
// 需要手机 App 钱包扫码接入时，到 cloud.walletconnect.com 申请后以 VITE_WC_PROJECT_ID 注入
export const WC_PROJECT_ID: string =
  import.meta.env.VITE_WC_PROJECT_ID ?? "cd61dsilverdev0000000000000000ab";
