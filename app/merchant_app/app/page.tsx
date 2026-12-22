import { asc, eq } from "drizzle-orm";
import Link from "next/link";
import { db } from "@/lib/db";
import { productTab } from "@/lib/schema";
import { fmtAmount } from "@/lib/format";

export const instant = false; // 阻塞渲染：每请求实时读库（cacheComponents 下需显式声明）

// 商品卡封面渐变（按 id 轮换，无图片字段的演示占位）
const GRADS = [
  "from-indigo-500 via-blue-500 to-cyan-400",
  "from-violet-500 via-purple-500 to-fuchsia-400",
  "from-emerald-500 via-teal-500 to-sky-400",
  "from-amber-500 via-orange-500 to-rose-400",
] as const;

// 商品列表（td_v3 §11.2）
export default async function Home() {
  const products = await db
    .select()
    .from(productTab)
    .where(eq(productTab.status, 1))
    .orderBy(asc(productTab.id));

  return (
    <>
      {/* Hero */}
      <section className="border-b border-slate-200/80 bg-gradient-to-b from-indigo-50/80 via-white to-white">
        <div className="mx-auto max-w-6xl px-4 py-12 text-center sm:px-6 sm:py-16">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-white px-3 py-1 text-xs font-medium text-indigo-600 ring-1 ring-indigo-200">
            <svg
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              className="h-3.5 w-3.5"
              aria-hidden="true"
            >
              <path d="M13 2 3 14h7l-1 8 10-12h-7z" />
            </svg>
            New season · Fast checkout
          </span>
          <h1 className="mt-4 text-3xl font-bold tracking-tight text-slate-900 sm:text-5xl">
            Great picks, checkout in seconds
          </h1>
          <p className="mx-auto mt-3 max-w-xl text-sm text-slate-500 sm:text-base">
            Pick a product and pay your way — quick, secure and hassle-free.
          </p>
        </div>
      </section>

      {/* 商品列表 */}
      <section className="mx-auto max-w-6xl px-4 py-8 sm:px-6 sm:py-12">
        <div className="mb-5 flex items-baseline justify-between">
          <h2 className="text-lg font-semibold text-slate-900">All products</h2>
          <span className="text-xs text-slate-400">{products.length} items</span>
        </div>

        {products.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-300 bg-white py-20 text-center text-sm text-slate-400">
            No products yet
          </div>
        ) : (
          <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 sm:gap-5">
            {products.map((p) => (
              <li key={p.id}>
                <Link
                  href={`/product/${p.id}`}
                  className="group block overflow-hidden rounded-2xl border border-slate-200 bg-white transition duration-200 hover:-translate-y-0.5 hover:shadow-lg hover:shadow-slate-200/60"
                >
                  <div
                    className={`flex aspect-[4/3] items-center justify-center bg-gradient-to-br ${GRADS[Number(p.id) % GRADS.length]}`}
                  >
                    <span className="text-6xl font-bold text-white/90 drop-shadow-sm transition group-hover:scale-105">
                      {p.title.slice(0, 1)}
                    </span>
                  </div>
                  <div className="p-4">
                    <h3 className="truncate font-medium text-slate-900 transition group-hover:text-indigo-600">
                      {p.title}
                    </h3>
                    <div className="mt-2 flex items-baseline justify-between">
                      <p className="font-bold text-emerald-600">
                        <span className="text-lg">{fmtAmount(p.price)}</span>
                        <span className="ml-1 text-xs font-medium">TokenA</span>
                      </p>
                      <span className="text-xs text-slate-400">Stock {p.stock}</span>
                    </div>
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
