import { eq } from "drizzle-orm";
import { db } from "@/lib/db";
import { merchantOrderTab } from "@/lib/schema";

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
    pay_status: order.payStatus,
    order_status: order.orderStatus,
    cashier_url: order.payId
      ? `http://localhost:8088/?pay_id=${order.payId}&redirect=${encodeURIComponent(
          `http://localhost:8089/order/${order.orderNo}`,
        )}`
      : "",
  });
}
