# frontend_svr（收银台）

纯静态收银台：原生 HTML + 原生 JS，零框架、零构建、零 npm（仅 CDN 引二维码库 `qrcode@1.5.3`），nginx:alpine 托管，端口 8088。

## 本地运行

```bash
# 方式一：docker
docker build -t coin-pay-cashier app/frontend_svr/
docker run --rm -p 8088:8088 coin-pay-cashier

# 方式二：任意静态服务器直接服务本目录
cd app/frontend_svr && python3 -m http.server 8088
```

访问入口（从商户页跳转）：

```
http://localhost:8088/?pay_id=P...&redirect=<回跳商户地址>
```

- `pay_id`：必填，支付单号；缺失时页面提示且不轮询。
- `redirect`：可选，商户回跳地址；仅在订单终态（过期面板）出现「返回商户」按钮，仅放行 http/https。

## 状态流转

页面每 3s 轮询 `GET {API_BASE}/api/v1/cashier/payments/{pay_id}`（进入页面立即查一次），按 `status` 渲染：

| 后端 status | 页面展示 | 轮询 |
|---|---|---|
| CREATED / WAITING_PAYMENT | 等待支付（二维码 + 地址 + 倒计时） | 继续 |
| DETECTED / CONFIRMING（预留中间态） | 已收到待确认 | 继续 |
| CONFIRMED | 已完成 + toast「支付成功」 | 停止 |
| EXPIRED | 已过期 + 固定文案「订单已过期。若您已转账，请联系商家客服并提供交易哈希」（+ 返回商户按钮） | 停止 |
| CLOSED / CANCELED | 已过期面板（对应文案）+ toast | 停止 |

- 接口异常 / 后端未启动：显示「网络异常，继续重试中…」，**不停轮询**。
- 倒计时基于 `expire_at`（RFC3339）每秒刷新为 mm:ss；到 0 停止并显示 `00:00`；无 `expire_at` 或已终态不显示。

## API_BASE 修改点

`app.js` 顶部：

```js
var API_BASE = "http://localhost:8081"; // 生产环境改同域反代相对路径
```

生产部署把 nginx（本目录 `nginx.conf` 或网关）的 `/api` 反代到 api_svr，并将 `API_BASE` 置为 `""` 即可同域访问。

## 文件

| 文件 | 说明 |
|---|---|
| `index.html` | 收银台单页结构 |
| `app.js` | 参数解析、轮询、状态渲染、倒计时、复制、toast |
| `style.css` | 居中卡片布局（含手机宽度 `@media` 适配） |
| `nginx.conf` | 8088 端口、SPA 回退、静态缓存策略（index.html 不缓存） |
| `Dockerfile` | nginx:alpine 镜像 |
