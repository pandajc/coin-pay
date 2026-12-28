// 退款 EIP-712 消息构造（支付页退款按钮 → 用户钱包签名 → POST 收银台退款接口）。
//
// 与后端 common/eip712 逐字段一致（domain/types/字段顺序）——后端按恢复出的签名者
// == 原支付钱包校验，任何字段漂移都会被验签拒绝；互操作性由
// common/eip712/refund_test.go 的 viem 生成向量锁定。
// 金额不在签名内：退款额 = 晚付实付，由服务端按 ORDER_CLOSED 回执定死。
import type { Address } from "viem";
import type { Payment } from "./api";

export const REFUND_DOMAIN = { name: "CoinPay", version: "1" } as const;

// EIP712Domain 显式给出（字段顺序 name/version/chainId 与 Go 侧 Types 定义一致）
export const REFUND_TYPES = {
  EIP712Domain: [
    { name: "name", type: "string" },
    { name: "version", type: "string" },
    { name: "chainId", type: "uint256" },
  ],
  CoinPayRefund: [
    { name: "merchantId", type: "uint256" },
    { name: "merchantOrderId", type: "string" },
    { name: "payId", type: "string" },
    { name: "payer", type: "address" },
    { name: "nonce", type: "uint256" },
    { name: "timestamp", type: "uint256" },
    { name: "coinPayRefund", type: "bool" },
  ],
} as const;

export interface RefundMessage {
  merchantId: bigint;
  merchantOrderId: string;
  payId: string;
  payer: Address;
  nonce: bigint;
  timestamp: bigint;
  coinPayRefund: boolean;
}

// 随机 uint256 nonce（防重放；服务端 (merchant_id, nonce) 唯一键兜底）
export function newNonce(): bigint {
  const bytes = new Uint8Array(32);
  crypto.getRandomValues(bytes);
  let hex = "";
  for (const b of bytes) hex += b.toString(16).padStart(2, "0");
  return BigInt(`0x${hex}`);
}

// 组装待签名消息（payer=连接的钱包地址，须为原支付钱包，后端强制比对；
// uint256 用 bigint，viem 序列化与十进制字符串一致）
export function buildRefundMessage(payment: Payment, payer: Address): RefundMessage {
  return {
    merchantId: BigInt(payment.merchant_id ?? 0),
    merchantOrderId: payment.merchant_order_no ?? "",
    payId: payment.pay_id,
    payer,
    nonce: newNonce(),
    timestamp: BigInt(Math.floor(Date.now() / 1000)),
    coinPayRefund: true,
  };
}
