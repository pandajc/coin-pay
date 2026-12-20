import { and, eq } from "drizzle-orm";
import { db } from "@/lib/db";
import { merchantOrderTab, productTab } from "@/lib/schema";
import { createPayment } from "@/lib/gateway";

// POST /api/orders {productId}：创建本地订单 + 调网关建支付单（下单主流程）
export async function POST(req: Request) {
  let productId: number;
  try {
    const body: unknown = await req.json();
    const obj = body as Record<string, unknown>;
    const v = obj.productId;
    if (typeof v !== "number" || !Number.isFinite(v)) {
      return Response.json({ error: "productId required" }, { status: 400 });
    }
    productId = v;
  } catch {
    return Response.json({ error: "invalid json" }, { status: 400 });
  }

  // 1. 商品
  const [product] = await db
    .select()
    .from(productTab)
    .where(and(eq(productTab.id, productId), eq(productTab.status, 1)))
    .limit(1);
  if (!product) {
    return Response.json({ error: "product not found" }, { status: 404 });
  }

  // 2. 本地订单（order_no 即建支付单的 merchant_order_no，本身唯一）
  const orderNo = `MO${Date.now()}${Math.floor(1000 + Math.random() * 9000)}`;
  const [order] = await db
    .insert(merchantOrderTab)
    .values({
      orderNo,
      productId: product.id,
      productTitle: product.title,
      amount: product.price,
      orderStatus: "CREATED",
      payStatus: "CREATED",
    })
    .returning();

  // 3. 调网关建支付单；失败则本地订单关闭并返回 502（主流程不掩盖失败）
  try {
    const pay = await createPayment(orderNo, product.price);
    await db
      .update(merchantOrderTab)
      .set({ payId: pay.pay_id, payStatus: "WAITING_PAYMENT", updatedAt: new Date() })
      .where(eq(merchantOrderTab.id, order.id));

    return Response.json({
      order_no: orderNo,
      pay_id: pay.pay_id,
      cashier_url: pay.cashier_url,
      amount: product.price,
    });
  } catch (err) {
    await db
      .update(merchantOrderTab)
      .set({ orderStatus: "CLOSED", updatedAt: new Date() })
      .where(eq(merchantOrderTab.id, order.id));
    const msg = err instanceof Error ? err.message : String(err);
    return Response.json({ error: `gateway unavailable: ${msg}` }, { status: 502 });
  }
}
