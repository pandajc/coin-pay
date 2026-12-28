"use client";

import { useState } from "react";

// 购买按钮：POST /api/orders 建单 → 直接跳网关收银台（中间不再插商户"等待支付"页）。
// 收银台 URL 附 redirect=商户订单页：支付完成/过期后 "Back to merchant" 回到订单状态页。
export function BuyButton({ productId }: { productId: number }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function buy() {
    setBusy(true);
    setError("");
    try {
      const res = await fetch("/api/orders", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ productId }),
      });
      const data: unknown = await res.json();
      const obj = data as Record<string, unknown>;
      if (!res.ok) {
        const msg = typeof obj.error === "string" ? obj.error : `HTTP ${res.status}`;
        throw new Error(msg);
      }
      const orderNo = typeof obj.order_no === "string" ? obj.order_no : "";
      const cashierUrl = typeof obj.cashier_url === "string" ? obj.cashier_url : "";
      if (!cashierUrl) throw new Error("Missing checkout URL");
      const target = new URL(cashierUrl);
      if (orderNo) {
        target.searchParams.set("redirect", `${window.location.origin}/order/${orderNo}`);
      }
      // 整页跳转离开商家站点（收银台是独立应用）；失败时 busy 复位留在本页
      window.location.assign(target.toString());
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  }

  return (
    <div>
      <button
        onClick={buy}
        disabled={busy}
        className="flex w-full items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-indigo-500 to-violet-500 px-6 py-3 text-sm font-semibold text-white shadow-lg shadow-indigo-500/25 transition hover:from-indigo-400 hover:to-violet-400 active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-60 sm:w-auto sm:min-w-48"
      >
        {busy && (
          <svg viewBox="0 0 24 24" fill="none" className="h-4 w-4 animate-spin" aria-hidden="true">
            <circle cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" className="opacity-25" />
            <path d="M22 12a10 10 0 0 1-10 10" stroke="currentColor" strokeWidth="4" strokeLinecap="round" />
          </svg>
        )}
        {busy ? "Redirecting to checkout…" : "Buy now"}
      </button>
      <p className="mt-2 text-xs text-slate-400">
        You&apos;ll be redirected to checkout to complete payment
      </p>
      {error && (
        <p className="mt-2 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-600 ring-1 ring-red-200">
          {error}
        </p>
      )}
    </div>
  );
}
