# coin-pay

简体中文 | [English](README.en.md)

> 本项目为个人学习项目，仅用于技术演示与交流，禁止用于生产环境、商业场景，未经许可不得二次分发或制作衍生作品。

coin-pay 是一个**托管型、全自动的 Web3 收单网关**：商户通过 HTTP + HMAC 接口创建支付单、接收异步回调，用户在收银台发起一笔普通链上转账即完成付款；收款地址分配、扫链确认、复式记账、资金归集与结算打款由平台托管完成，商户全程不接触私钥、无需链上开发。

实现上分为 7 个 go-zero 微服务，事件经 Kafka 流转，归集由 Solidity 合约批量执行，账本采用复式记账并每日对账；本地 anvil 演示链上已端到端跑通「下单 → 付款 → 确认回调 → 归集 → 结算打款」全流程。设计与实现细节见下方[系统特性](#系统特性)。


## 支付演示

https://github.com/user-attachments/assets/20aceef9-5625-4626-a371-e5386208914a

> 内嵌播放不可用时，可直接打开 [docs/coinpay.mp4](docs/coinpay.mp4)。

## 系统特性

### 地址与密钥

- 地址池采用 BIP44 父子两级派生：父私钥经 AES-256-GCM 加密存储于 LevelDB，子私钥不落盘，签名时按需派生、用后即毁。
- 派生达到种子上限后自动生成新种子并切换；旧种子保留，历史地址在归集、退款场景下仍可补签。
- 全系统仅 sign_svr 接触私钥，其余服务（含归集与打款）只凭地址与 key_ref 调用签名接口；签名恢复出的地址必须与派生地址一致（单测断言）。

### 资金与账

- 入账、扣费、归集、加油、退款等每类资金动作均成对生成复式分录，entry_no 唯一键保证消息重投不产生重复记账；商户余额分 Pending / Available / Settled 三层。
- 每日对账结果落库；当日账不平则冻结新的结算批次，待核查后恢复。
- 归集走 BatchSweep 合约：batchId 按批次内容派生，链上 executedBatches 防重放，同一批次不可能重复执行；owner/operator 分权，operator 仅可执行归集操作、无权变更合约配置；归集前由合约批量加油（fuel，为收款地址批量补充 gas），gas 即时转发、平台不留存。
- 晚付退款要求原支付者本人以 EIP-712 签名发起（前端 viem 生成，后端存有互操作测试向量）；退款钱包出金先落库交易哈希再广播，异常时告警转人工处理而非自动重发，杜绝双花。

### 投递与可靠性

- 消息全部 at-least-once，通过 DB 唯一键与状态机 CAS 收敛：Kafka 重投、服务重启重放均不会产生重复记账或重复回调。
- 回调投递与 Kafka 消费解耦：商家接口再慢也只影响其自身的回调通知，不会波及其他商家。
- 每个商户可单独配置限流、并发上限与熔断参数（修改 DB 字段即生效，无需重启）；接口连续失败自动熔断并指数冷却，重试耗尽转入死信，服务重启后自动续投。

## 技术栈

| 层 | 技术 |
|---|---|
| 后端 | Go 1.26 · go-zero v1.10.3（REST + gRPC 直连模式） |
| 存储 | PostgreSQL（GORM + gorm gen 类型安全 DAO）· Redis（nonce 防重放 / 延迟队列 ZSet+Lua） |
| 消息 | Kafka 4.x（KRaft 单节点，`cpay.*` 事件，手动 commit） |
| 链上 | go-ethereum · Foundry（forge 测试/anvil 演示链）· OpenZeppelin |
| 钱包 | BIP39/BIP32（go-bip39 + go-bip32）· LevelDB 密钥库 · EIP-712 退款签名 |
| DI | kessoku（编译期依赖注入） |
| 收银台 | React 19 · Vite 7 · wagmi + RainbowKit · viem · Tailwind v4 |
| 演示商城 | Next.js 16 · drizzle-orm · Tailwind v4 |

## 架构

![系统架构图](docs/architecture.svg)

> 图源（mermaid）：[docs/architecture.md](docs/architecture.md)

### 服务与端口

| 服务 | 端口 | 职责 |
|---|---|---|
| api_svr | 8081 | REST：商户建单/查单/取消（HMAC 完整验签：时间窗 + nonce 防重放 + 常量时间比较）、admin 3 接口、收银台查询/退款接口、cashier_url 签发 |
| order_svr | 8082 | gRPC：幂等建单/查询；消费 payment.confirmed 推状态机（含 EXPIRED 复活）；过期扫描（EXPIRED → CLOSED → 地址冷却） |
| wallet_svr | 8083 | gRPC：地址池 Acquire/Release（CAS）；复式账本记账；结算批次生成（Pending → Available → GENERATED）；地址派生补给轮 |
| sign_svr | 8084 | gRPC：唯一持钥方。BIP39 多种子（AES-GCM 存 LevelDB）、BIP44 派生、SignRawTx/SignBatch（子私钥即用即毁） |
| chain_svr | 8085 | worker：扫链监听 Transfer 事件判定入账（多付/欠付/迟到复活/异常资金分级）；归集执行器（加油 → 授权 → 合约批量归集）；退款执行器；余额快照轮 |
| callback_svr | 8086 | worker：消费确认事件投递商户回调（准入闸 + 熔断 + 退避重试 + 死信 + DB 商户参数热生效） |
| settle_svr | 8087 | gRPC 查询 + 打款 worker（GENERATED → 冷钱包转账 → CONFIRMED → RecordSettleOut）+ 对账轮 |
| frontend_svr | 8088 | 收银台：资产选择、二维码、钱包直连付款、退款申请面板 |
| merchant_app | 8089 | 独立演示商城：商品/下单/订单轮询/取消（通过网关代理） |

## 主流程时序图

### 支付确认链路（下单 → 回调）

![支付确认链路时序图](docs/flow-payment.svg)

> 图源（mermaid）：[docs/flow-payment.md](docs/flow-payment.md)

### 归集与结算链路（资金落库 → 打款）

![归集与结算链路时序图](docs/flow-settlement.svg)

> 图源（mermaid）：[docs/flow-settlement.md](docs/flow-settlement.md)

## 目录结构

```
coin-pay/
├── service/            # 7 个 Go 微服务（go-zero），见上表
├── app/
│   ├── frontend_svr/   # 收银台（React 19 + Vite + RainbowKit）
│   └── merchant_app/   # 演示商城（Next.js 16）
├── common/             # 公共包：hmac / eip712 / mq(Kafka) / secret / dao(repo+gen) / consts / chain
├── contracts/          # Foundry 工程：BatchSweep.sol + MockERC20.sol + Deploy.s.sol
├── pkg/contract/       # abigen 生成的合约绑定
├── deploy/
│   ├── sql/            # 001~006 建表 SQL（cpay_db + cpay_merchant_db）
│   ├── gen/            # gorm gen 入口（schema 变更后 make gen）
│   ├── e2e/            # 真链集成测试（make e2e）
│   ├── test/           # admin 注册等测试脚本
│   └── start.sh        # 一键构建/启停
├── docs/               # 架构与时序图（mermaid 源 + SVG）+ 支付演示视频
├── td_v3.md            # 技术方案（现行，含全部决策记录）
└── PROGRESS.md         # 进度看板
```

## 环境要求

| 依赖 | 版本 | 用途 |
|---|---|---|
| Go | ≥ 1.26 | 后端微服务 |
| Node.js | ≥ 20 | 收银台（Vite 7）+ 商城（Next.js 16） |
| Docker + Compose | — | Kafka（4.x KRaft，宿主 **9093**）+ anvil（宿主 **8546**） |
| Foundry | 最新 | 合约编译/测试/部署（forge / cast） |
| PostgreSQL | 14+ | 业务库（cpay_db / cpay_merchant_db） |
| Redis | 6+ | nonce 防重放 / 延迟队列 |

> PG / Redis 不在本项目 compose 内，需自行保证在跑（本机安装或自备容器均可）；本项目 compose 只含 Kafka 与 anvil。

## 开发步骤

### 1. 拉起基础设施

```bash
docker compose up -d        # kafka :9093 + anvil :8546（数据卷持久化）
```

### 2. 初始化数据库

按顺序执行 `deploy/sql/` 下的 SQL（001~006 前四个是必跑的增量脚本，含商户库与演示商品）：

```bash
psql -h 127.0.0.1 -f deploy/sql/001_cpay_db.sql
psql -h 127.0.0.1 -f deploy/sql/002_cpay_merchant_db.sql
psql -h 127.0.0.1 -f deploy/sql/003_callback_delivery.sql
psql -h 127.0.0.1 -f deploy/sql/004_refund.sql
psql -h 127.0.0.1 -f deploy/sql/005_merchant_callback_cfg.sql
psql -h 127.0.0.1 -f deploy/sql/006_reconcile_result.sql
```

### 3. 部署合约（全新 anvil 链）

```bash
cd contracts
cp .env.example .env        # 填 DEPLOYER_PRIVATE_KEY（本地用 anvil 预置账户 key0）
forge script script/Deploy.s.sol --rpc-url http://127.0.0.1:8546 --broadcast
```

部署脚本一键完成部署 + 授权 + mint。部署地址由 nonce 确定，与 `chain_svr.yaml` / `token_meta_tab` 预置一致，配置零改动；**重置链后重跑即可复现原地址**。

### 4. 配置 sign_svr 密钥

```bash
cd service/sign_svr
cp .env.example .env        # SIGN_SECRET_ENC_KEY（KEK）+ SIGN_WALLET_IMPORT_FEE/REFUND
                            # 本地 fee=anvil key0、refund=anvil key1 私钥
```

首次启动自动生成助记词（持久化于 `.data/sign_svr/`，跨重启不变）。**平台钱包需注资**：从 anvil 预置账户向 sweep / cold 钱包转入少量 native 作为 gas（fee/refund 钱包使用 anvil 预置私钥，无需额外注资）。

### 5. 编译并启动全部服务

```bash
make start                  # kill 端口占用 → build 7 服务 → 拉起全部（含两个前端）
```

前端首次运行需先安装依赖：

```bash
cd app/frontend_svr && npm install
cd app/merchant_app && npm install
```

### 6. 注册演示商户

```bash
bash deploy/test/admin_register_merchant.sh   # 生成商户号 / api_key / api_secret（明文仅本次返回）
```

将 `api_key` / `api_secret` 填入 `app/merchant_app/.env.local`（参考 `.env.example`）。

### 7. 跑通演示流程

```bash
make e2e                    # 真链集成测试（8 用例，服务未启动的用例自动跳过）
```

或手动走一遍：商城（:8089）选择商品下单 → 跳转收银台（:8088）→ MetaMask 付款 → 订单页轮询至 PAID → 后台查看归集（sweep_tx_tab）→ 结算打款（settlement_batch_tab / payout_task）。

## 常用命令

| 命令 | 说明 |
|---|---|
| `make build` | 编译 7 个 Go 服务到 `bin/` |
| `make start` | 一键启动（含前端） |
| `make stop` | 一键停止全部服务 |
| `make gen` | schema 变更后重新生成 gorm DAO |
| `make e2e` | 真链集成测试 |
| `cd contracts && forge test` | 合约单测（21 用例，含 fuzz） |
| `go test ./common/... ./service/...` | Go 单测 + 真库集成测试 |

## 注意事项

- **重置 / 更换 anvil 链后必须重置扫链 checkpoint**：`UPDATE chain_checkpoint_tab SET last_block = 0 WHERE chain_id = 31337`，否则扫描器会因 `from > target` 静默空转（付款交易不会被扫到）。合约重跑 Deploy.s.sol 即可在全新链上复现原地址，无需改配置。
- 本机若还跑着其他项目的 Kafka/anvil（9092/8545），注意端口区分：本项目固定 **9093 / 8546**。
- 私钥 / KEK 一律走 `.env`（已 gitignore），不进 yaml、不进 DB；Go 测试中的 anvil 预置私钥为公开测试钥，属行业惯例。
