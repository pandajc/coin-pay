import { eq } from "drizzle-orm";
import { db } from "@/lib/db";
import { cancelPayment } from "@/lib/gateway";
import { merchantOrderTab } from "@/lib/schema";

// POST /api/orders/[orderNo]：取消订单（网关取消支付单 → 本地置 CANCELED；已终态拒绝）
export async function POST(
  _req: Request,
  ctx: { params: Promise<{ orderNo: string }> },
) {
  const { orderNo } = await ctx.params;
  const [order] = await db
    .select()
    .from(merchantOrderTab)
    .where(eq(merchantOrderTab.orderNo, orderNo))
    .limit(1);
  if (!order) {
    return Response.json({ error: "order not found" }, { status: 404 });
  }
  if (!order.payId) {
    return Response.json({ error: "payment not created yet" }, { status: 409 });
  }
  if (
    order.orderStatus === "PAID" ||
    order.orderStatus === "CLOSED" ||
    order.orderStatus === "CANCELED"
  ) {
    return Response.json({ error: `order already ${order.orderStatus}` }, { status: 409 });
  }

  try {
    const r = await cancelPayment(order.payId);
    await db
      .update(merchantOrderTab)
      .set({
        payStatus: r.status || "CANCELED",
        orderStatus: "CANCELED",
        updatedAt: new Date(),
      })
      .where(eq(merchantOrderTab.orderNo, orderNo));
    return Response.json({ ok: true, pay_status: r.status });
  } catch (e) {
    return Response.json(
      { error: e instanceof Error ? e.message : String(e) },
      { status: 502 },
    );
  }
}

// GET /api/orders/[orderNo]：订单状态（前端轮询）
export async function GET(
  _req: Request,
  ctx: { params: Promise<{ orderNo: string }> },
) {
  const { orderNo } = await ctx.params;
  const [order] = await db
    .select()
    .from(merchantOrderTab)
    .where(eq(merchantOrderTab.orderNo, orderNo))
    .limit(1);
  if (!order) {
    return Response.json({ error: "order not found" }, { status: 404 });
  }

  return Response.json({
    order_no: order.orderNo,
    product_title: order.productTitle,
    amount: order.amount,
    pay_id: order.payId ?? "",
    expire_at: order.expireAt ? order.expireAt.toISOString() : "",
    pay_status: order.payStatus,
    order_status: order.orderStatus,
    cashier_url: order.payId
      ? `http://localhost:8088/?pay_id=${order.payId}&redirect=${encodeURIComponent(
          `http://localhost:8089/order/${order.orderNo}`,
        )}`
      : "",
  });
}
