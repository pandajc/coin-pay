import { eq } from "drizzle-orm";
import { db } from "@/lib/db";
import { merchantOrderTab } from "@/lib/schema";
import { verifyCallbackSignature } from "@/lib/gateway";

// POST /api/callback：网关回调（td_v3 §10.3）
// 头：X-Event-Id / X-Timestamp / X-Signature（HMAC(secret, ts + "\n" + body)）
// 按 pay_id 幂等更新订单，必须响应 2xx
export async function POST(req: Request) {
  const raw = await req.text();
  const ts = req.headers.get("x-timestamp") ?? "";
  const sig = req.headers.get("x-signature") ?? "";

  // TODO(td_v3 §4.4)：时间戳 ±300s 校验（重放窗口）
  if (!ts || !sig || !verifyCallbackSignature(ts, raw, sig)) {
    return new Response("invalid signature", { status: 401 });
  }

  let payId = "";
  let status = "";
  try {
    const parsed: unknown = JSON.parse(raw);
    const obj = parsed as Record<string, unknown>;
    payId = typeof obj.pay_id === "string" ? obj.pay_id : "";
    status = typeof obj.status === "string" ? obj.status : "";
  } catch {
    return new Response("invalid payload", { status: 400 });
  }
  if (!payId) {
    return new Response("pay_id required", { status: 400 });
  }

  const confirmed = status === "" || status === "CONFIRMED";
  await db
    .update(merchantOrderTab)
    .set({
      payStatus: confirmed ? "CONFIRMED" : status,
      orderStatus: confirmed ? "PAID" : "CLOSED",
      lastCallback: raw,
      updatedAt: new Date(),
    })
    .where(eq(merchantOrderTab.payId, payId));

  return new Response("ok", { status: 200 });
}
