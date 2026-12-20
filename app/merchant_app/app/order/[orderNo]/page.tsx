import { OrderClient } from "./order-client";

export const instant = false; // 阻塞渲染：动态路由，每请求实时渲染（cacheComponents 下需显式声明）

// 订单状态页（server 包装 + client 轮询组件）
export default async function OrderPage(ctx: { params: Promise<{ orderNo: string }> }) {
  const { orderNo } = await ctx.params;
  return <OrderClient orderNo={orderNo} />;
}
