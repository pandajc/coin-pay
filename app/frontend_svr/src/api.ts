import { API_BASE } from "./config";

export interface Payment {
  pay_id: string;
  status: string;
  merchant_id?: number;
  merchant_order_no: string;
  expected_amount: string;
  paid_amount: string;
  deposit_addr: string;
  token: string;
  chain_id: number;
  expire_at: string | null;
  // 退款视图（晚付异常订单）：refundable=true 展示退款按钮；
  // 已申请后 refund_status = PENDING/SENDING/CONFIRMED/FAILED
  refundable?: boolean;
  refund_status?: string | null;
}

export interface RefundReqBody {
  merchant_id: number;
  merchant_order_no: string;
  payer: string;
  nonce: string;
  timestamp: string;
  coin_pay_refund: boolean;
  signature: string;
}

export interface RefundResp {
  refund_no: string;
  pay_id: string;
  status: string;
  amount: string;
  payer: string;
  idempotent: boolean;
}

export interface TokenMeta {
  token_addr: string;
  name?: string;
  symbol?: string;
  decimals?: number;
}

// 收银台轮询：GET /api/v1/cashier/payments/{pay_id}（CashierSecret 配置后需带 ?t=HMAC 凭证）
export async function fetchPayment(payId: string, token?: string): Promise<Payment> {
  const qs = token ? `?t=${encodeURIComponent(token)}` : "";
  const res = await fetch(
    `${API_BASE}/api/v1/cashier/payments/${encodeURIComponent(payId)}${qs}`,
    { headers: { Accept: "application/json" } },
  );
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return (await res.json()) as Payment;
}

// 收银台提交退款申请（支付页退款按钮；真实鉴权=用户 EIP-712 签名，见 refund.ts）
export async function submitRefund(
  payId: string,
  body: RefundReqBody,
  token?: string,
): Promise<RefundResp> {
  const qs = token ? `?t=${encodeURIComponent(token)}` : "";
  const res = await fetch(
    `${API_BASE}/api/v1/cashier/payments/${encodeURIComponent(payId)}/refund${qs}`,
    {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(body),
    },
  );
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(text || `HTTP ${res.status}`);
  }
  return (await res.json()) as RefundResp;
}

// token 元数据（公开接口，wallet_svr 转发）：symbol/decimals 用于展示与转账金额换算
export async function fetchTokens(chainId: number): Promise<TokenMeta[]> {
  try {
    const res = await fetch(`${API_BASE}/api/v1/tokens?chainId=${chainId}`);
    if (!res.ok) return [];
    const data: unknown = await res.json();
    // 兼容 {tokens:[...]} 包装与裸数组两种返回
    const list = Array.isArray(data)
      ? data
      : data && typeof data === "object" && Array.isArray((data as { tokens?: unknown }).tokens)
        ? ((data as { tokens: unknown[] }).tokens as TokenMeta[])
        : [];
    return list;
  } catch {
    return [];
  }
}
