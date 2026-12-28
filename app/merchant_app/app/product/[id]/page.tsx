import { and, eq } from "drizzle-orm";
import Link from "next/link";
import { notFound } from "next/navigation";
import { db } from "@/lib/db";
import { productTab } from "@/lib/schema";
import { fmtAmount } from "@/lib/format";
import { listTokens } from "@/lib/gateway";
import { BuyButton } from "./buy-button";

export const instant = false; // 阻塞渲染：每请求实时读库

const GRADS = [
  "from-indigo-500 via-blue-500 to-cyan-400",
  "from-violet-500 via-purple-500 to-fuchsia-400",
  "from-emerald-500 via-teal-500 to-sky-400",
  "from-amber-500 via-orange-500 to-rose-400",
] as const;

const GUARANTEES = [
  { title: "Secure payment", desc: "Every order is protected by the payment gateway" },
  { title: "Pay your way", desc: "QR code or browser wallet at checkout" },
  { title: "Automatic updates", desc: "Order status updates on its own once paid" },
] as const;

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

  const grad = GRADS[Number(product.id) % GRADS.length];

  // 支持的支付代币（服务端拉网关登记代币，只展示不选择——选币在收银台/建单时已定）
  // 拉取失败不阻塞详情页：展示通用文案
  const payTokens = await listTokens().catch(() => []);

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6 sm:py-10">
      {/* 面包屑 */}
      <nav className="flex items-center gap-1.5 text-sm text-slate-400">
        <Link href="/" className="transition hover:text-indigo-600">
          Home
        </Link>
        <span aria-hidden="true">/</span>
        <span className="text-slate-600">Product</span>
      </nav>

      <div className="mt-6 grid gap-8 md:grid-cols-2 md:gap-10">
        {/* 封面 */}
        <div
          className={`flex aspect-square items-center justify-center rounded-2xl bg-gradient-to-br ${grad} shadow-sm`}
        >
          <span className="text-[7rem] font-bold leading-none text-white/90 drop-shadow sm:text-[9rem]">
            {product.title.slice(0, 1)}
          </span>
        </div>

        {/* 信息 */}
        <div className="flex flex-col">
          <h1 className="text-2xl font-bold tracking-tight text-slate-900 sm:text-3xl">
            {product.title}
          </h1>
          <p className="mt-4 flex items-baseline gap-1">
            <span className="text-3xl font-bold text-emerald-600 sm:text-4xl">
              {fmtAmount(product.price)}
            </span>
            <span className="text-sm font-medium text-emerald-600">TokenA</span>
          </p>
          <p className="mt-2 text-xs text-slate-400">
            In stock: {product.stock} · Price shown in TokenA
          </p>

          {/* 服务保障 */}
          <ul className="mt-6 space-y-3 rounded-xl bg-white p-4 ring-1 ring-slate-200">
            {GUARANTEES.map((g) => (
              <li key={g.title} className="flex items-start gap-3">
                <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-indigo-50 text-indigo-500">
                  <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    className="h-3 w-3"
                    aria-hidden="true"
                  >
                    <path d="m5 13 4 4L19 7" />
                  </svg>
                </span>
                <div>
                  <p className="text-sm font-medium text-slate-700">{g.title}</p>
                  <p className="text-xs text-slate-400">{g.desc}</p>
                </div>
              </li>
            ))}
          </ul>

          {/* 购买面板 */}
          <div className="mt-auto border-t border-slate-200 pt-6 md:mt-8">
            <p className="mb-3 flex flex-wrap items-center gap-1.5 text-xs text-slate-400">
              {payTokens.length > 0 ? (
                <>
                  Accepted payment
                  {payTokens.map((t) => (
                    <span
                      key={t.token_addr}
                      className="rounded-md bg-slate-100 px-1.5 py-0.5 font-medium text-slate-600 ring-1 ring-slate-200"
                    >
                      {t.symbol || t.name}
                    </span>
                  ))}
                </>
              ) : (
                "Crypto payment at checkout"
              )}
            </p>
            <BuyButton productId={product.id} />
          </div>
        </div>
      </div>
    </div>
  );
}
