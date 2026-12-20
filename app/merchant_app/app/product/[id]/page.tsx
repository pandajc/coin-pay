import { and, eq } from "drizzle-orm";
import Link from "next/link";
import { notFound } from "next/navigation";
import { db } from "@/lib/db";
import { productTab } from "@/lib/schema";
import { BuyButton } from "./buy-button";


export const instant = false; // 阻塞渲染：每请求实时读库

// 商品详情 + 购买（td_v3 §11.2）
export default async function ProductPage(ctx: { params: Promise<{ id: string }> }) {
  const { id } = await ctx.params;
  const productId = Number(id);
  if (!Number.isFinite(productId)) notFound();

  const [product] = await db
    .select()
    .from(productTab)
    .where(and(eq(productTab.id, productId), eq(productTab.status, 1)))
    .limit(1);
  if (!product) notFound();

  return (
    <main className="mx-auto max-w-2xl p-8">
      <Link href="/" className="text-blue-600">
        ← 返回列表
      </Link>
      <h1 className="text-2xl font-bold mt-4">{product.title}</h1>
      <p className="text-3xl text-emerald-600 font-bold my-4">{product.price} TokenA</p>
      <p className="text-gray-500">库存：{product.stock}</p>

      <div className="mt-6">
        <BuyButton productId={product.id} />
      </div>
    </main>
  );
}
