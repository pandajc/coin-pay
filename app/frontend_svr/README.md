# frontend_svr（收银台）

React 19 + RainbowKit + Tailwind CSS v4 收银台（Vite 构建，静态产物由 nginx:alpine 托管，端口 8088），页面文案为英文。

- **钱包直付**：点「Pay with wallet」弹出 RainbowKit 连接弹窗（浏览器扩展钱包 MetaMask 等），已连接则直接构造 ERC20 `transfer(收款地址, 应付金额)` 由钱包签名广播；跨网络自动切链。
- **扫码支付**：收款地址二维码由 `qrcode` npm 包**构建期本地打包**（旧版走 CDN 加载会失败，现已去除 CDN 依赖）。
- **状态轮询**：每 3s 查 `GET /api/v1/cashier/payments/{pay_id}`，按四态渲染（Waiting / Confirming / Completed / Expired），终态停轮询。
- **文案语言**：页面用户可见文案为英文（2026-12-22 起）；EXPIRED 固定文案改为 "This order has expired. If you already paid, please contact merchant support with your transaction hash"。

## 本地运行

```bash
cd app/frontend_svr
npm install
npm run dev        # vite dev，端口 8088，/api 代理到 127.0.0.1:8081（api_svr）
```

访问入口（从商户页跳转）：

```
http://localhost:8088/?pay_id=P...&redirect=<回跳商户地址>
```

- `pay_id`：必填，支付单号；缺失时页面提示且不轮询。
- `redirect`：可选，商户回跳地址；订单进入过期面板后显示「返回商户」，仅放行 http/https。
- `t`：可选，收银台访问凭证（api_svr 配置 `CashierSecret` 后必带，`t = HEX(HMAC-SHA256(secret, pay_id))`）。

## 配置（构建期环境变量）

| 变量 | 默认 | 说明 |
|---|---|---|
| `VITE_API_BASE` | `""` | api_svr 基地址；空 = 同源相对路径（dev 走 vite 代理 / 生产走 nginx 反代） |
| `VITE_CHAIN_RPC_URL` | `http://127.0.0.1:8546` | anvil RPC；钱包扩展首次连接按此添加网络（与 chain_svr 的 Chain.RpcURL 宿主端口一致） |
| `VITE_WC_PROJECT_ID` | dev 占位 | WalletConnect Cloud projectId；本地扩展钱包支付不依赖它，手机 App 钱包扫码接入时需申请替换 |

## 钱包支付链路（本地 anvil）

1. MetaMask 等扩展钱包添加网络：RPC `http://127.0.0.1:8546`、链 ID `31337`（首连时钱包会提示自动添加）。
2. 点「Pay with wallet」→ RainbowKit 弹窗选择钱包 → 点「Pay x TokenA」→ 钱包弹出签名确认。
3. 交易上链后 chain_svr 扫到 ERC20 Transfer 命中收款地址 → Kafka `payment.confirmed` → 订单 CONFIRMED，页面轮询同步为「已完成」。

> 注意：chain_svr 仅扫 **ERC20 Transfer**（不扫 native 转账），所以钱包直付走 token 合约 `transfer`，与扫码转账同一条确认链路。

## 状态流转

| 后端 status | 页面展示 | 轮询 |
|---|---|---|
| CREATED / WAITING_PAYMENT | Waiting（倒计时 + 钱包按钮 + 二维码） | 继续 |
| DETECTED / CONFIRMING | 「Transfer detected — waiting for block confirmations…」横幅 | 继续 |
| CONFIRMED | 绿色「Payment successful」+ toast | 停止 |
| EXPIRED / CLOSED / CANCELED | 过期面板（固定文案）+ toast（+ 返回商户按钮） | 停止 |

- 接口异常 / 后端未启动：显示「Network error — retrying…」，**不停轮询**。
- 倒计时基于 `expire_at`（RFC3339）每秒刷新为 mm:ss；无 `expire_at` 或已终态不显示。

## Docker

```bash
docker build -t coin-pay-cashier app/frontend_svr/
docker run --rm -p 8088:8088 coin-pay-cashier
```

nginx 将 `/api/` 反代到 `api_svr:8081`（见 `nginx.conf`，按实际部署改 upstream）；`index.html` 不缓存，`/assets/` 内容指纹长缓存。

## 文件

| 文件 | 说明 |
|---|---|
| `index.html` | 入口（root + module script） |
| `vite.config.ts` | react + tailwind 插件、8088 端口、/api 代理 |
| `src/config.ts` | API_BASE / 链 RPC / WC projectId（env 可覆盖） |
| `src/chain.ts` | anvil 链定义 + RainbowKit/wagmi config |
| `src/api.ts` | 支付单轮询、token 元数据 |
| `src/status.ts` | status → 四态映射、终态 toast / 面板文案 |
| `src/App.tsx` | 页面编排：轮询、金额、四态渲染、倒计时、复制、返回商户 |
| `src/components/PayWithWallet.tsx` | 连接钱包弹窗 + ERC20 transfer 支付 |
| `src/components/QrCard.tsx` | 本地打包 qrcode 渲染收款二维码 |
| `src/components/StatusSteps.tsx` / `Countdown.tsx` / `Toast.tsx` | 步骤条 / 倒计时 / toast |
| `nginx.conf` / `Dockerfile` | 静态托管（8088）+ 多阶段构建 |
