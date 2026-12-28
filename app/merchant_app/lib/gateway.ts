import crypto from "node:crypto";

// 支付网关 api_svr 客户端（服务端专用；td_v3 §10.1 签名规范）
const BASE = process.env.GATEWAY_BASE_URL ?? "http://127.0.0.1:8081";
const API_KEY = process.env.MERCHANT_API_KEY ?? "";
const API_SECRET = process.env.MERCHANT_API_SECRET ?? "";

const sha256Hex = (s: string) => crypto.createHash("sha256").update(s).digest("hex");
const hmacHex = (secret: string, stringToSign: string) =>
  crypto.createHmac("sha256", secret).update(stringToSign).digest("hex");

export interface CreatePaymentResult {
  pay_id: string;
  deposit_addr: string;
  expected_amount: string;
  expire_at: string;
  cashier_url: string;
}

/** 建支付单：POST /api/v1/payments（HMAC 鉴权，幂等键由网关按 merchant_id:order_no 生成） */
export async function createPayment(
  merchantOrderNo: string,
  amount: string,
  token?: string,
): Promise<CreatePaymentResult> {
  const body = JSON.stringify({
    merchant_order_no: merchantOrderNo,
    amount,
    chain_id: 31337,
    // 真链场景传合约地址（chain_svr 按合约地址监听/归集）；下单页选币传入，未选走环境默认
    token: token ?? process.env.TOKEN_ADDR ?? "0x9fE46736679d2D9a65F0992F2272dE9f3c7fa6e0",
  });
  const path = "/api/v1/payments";
  const ts = Math.floor(Date.now() / 1000).toString();
  const sig = hmacHex(API_SECRET, `${ts}\nPOST\n${path}\n${sha256Hex(body)}`);

  const res = await fetch(BASE + path, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Merchant-Key": API_KEY,
      "X-Timestamp": ts,
      "X-Nonce": crypto.randomUUID(),
      "X-Signature": sig,
    },
    body,
    cache: "no-store",
  });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`gateway ${res.status}: ${text.slice(0, 300)}`);
  }

  // 兼容 {code, data} 包装与裸响应两种形态
  const parsed: unknown = JSON.parse(text);
  const data = unwrapData(parsed);
  return {
    pay_id: str(data, "pay_id"),
    deposit_addr: str(data, "deposit_addr"),
    expected_amount: str(data, "expected_amount"),
    expire_at: str(data, "expire_at"),
    cashier_url: str(data, "cashier_url"),
  };
}

export interface TokenMeta {
  symbol: string;
  name: string;
  token_addr: string;
  decimals: number;
  chain_id: number;
}

/** 代币列表：GET /api/v1/tokens（公开接口，无需签名；下单页选币下拉） */
export async function listTokens(chainId = 31337): Promise<TokenMeta[]> {
  const res = await fetch(`${BASE}/api/v1/tokens?chainId=${chainId}`, {
    cache: "no-store",
  });
  if (!res.ok) {
    throw new Error(`gateway ${res.status}`);
  }
  const parsed: unknown = await res.json();
  // 兼容 {tokens:[...]} 包装与裸数组两种形态
  const arr = Array.isArray(parsed)
    ? parsed
    : parsed !== null &&
        typeof parsed === "object" &&
        Array.isArray((parsed as { tokens?: unknown }).tokens)
      ? ((parsed as { tokens: unknown[] }).tokens)
      : [];
  return arr.filter(
    (t): t is TokenMeta =>
      t !== null &&
      typeof t === "object" &&
      typeof (t as { token_addr?: unknown }).token_addr === "string" &&
      (t as { token_addr: string }).token_addr !== "",
  );
}

/** 取消支付单：POST /api/v1/payments/{pay_id}/cancel（HMAC 鉴权，body 为空串哈希参与签名） */
export async function cancelPayment(payId: string): Promise<{ ok: boolean; status: string }> {
  const path = `/api/v1/payments/${encodeURIComponent(payId)}/cancel`;
  const ts = Math.floor(Date.now() / 1000).toString();
  const sig = hmacHex(API_SECRET, `${ts}\nPOST\n${path}\n${sha256Hex("")}`);

  const res = await fetch(BASE + path, {
    method: "POST",
    headers: {
      "X-Merchant-Key": API_KEY,
      "X-Timestamp": ts,
      "X-Nonce": crypto.randomUUID(),
      "X-Signature": sig,
    },
    cache: "no-store",
  });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`gateway ${res.status}: ${text.slice(0, 300)}`);
  }
  const data = unwrapData(JSON.parse(text) as unknown);
  return { ok: data.ok === true, status: str(data, "status") };
}

/** 验证网关回调签名：X-Signature = HMAC(secret, timestamp + "\n" + body) */
export function verifyCallbackSignature(
  timestamp: string,
  rawBody: string,
  signature: string,
): boolean {
  const expect = hmacHex(API_SECRET, `${timestamp}\n${rawBody}`);
  const got = signature.trim().toLowerCase();
  if (got.length !== expect.length) return false;
  return crypto.timingSafeEqual(Buffer.from(expect), Buffer.from(got));
}

// ---- unknown 收窄工具（不使用 any） ----
function unwrapData(parsed: unknown): Record<string, unknown> {
  if (parsed !== null && typeof parsed === "object") {
    const obj = parsed as Record<string, unknown>;
    if (obj.data !== null && typeof obj.data === "object") {
      return obj.data as Record<string, unknown>;
    }
    return obj;
  }
  return {};
}

function str(obj: Record<string, unknown>, key: string): string {
  const v = obj[key];
  return typeof v === "string" ? v : "";
}
