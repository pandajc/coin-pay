import { API_BASE } from "./config";

export interface Payment {
  pay_id: string;
  status: string;
  merchant_order_no: string;
  expected_amount: string;
  paid_amount: string;
  deposit_addr: string;
  token: string;
  chain_id: number;
  expire_at: string | null;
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
