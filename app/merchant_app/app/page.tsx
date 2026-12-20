import { asc, eq } from "drizzle-orm";
import Link from "next/link";
import { db } from "@/lib/db";
import { productTab } from "@/lib/schema";


export const instant = false; // 阻塞渲染：每请求实时读库（cacheComponents 下需显式声明）

// 商品列表（td_v3 §11.2）
export default async function Home() {
  const products = await db
    .select()
    .from(productTab)
    .where(eq(productTab.status, 1))
    .orderBy(asc(productTab.id));

  return (
    <main className="mx-auto max-w-3xl p-8">
      <h1 className="text-2xl font-bold mb-6">演示商城（merchant_app）</h1>
      <ul className="grid gap-4">
        {products.map((p) => (
          <li key={p.id} className="border rounded-lg p-4 hover:shadow">
            <Link href={`/product/${p.id}`} className="flex justify-between items-center">
              <span className="text-lg font-medium">{p.title}</span>
              <span className="text-emerald-600 font-semibold">{p.price} TokenA</span>
            </Link>
          </li>
        ))}
        {products.length === 0 && <li className="text-gray-500">暂无商品</li>}
      </ul>
    </main>
  );
}
