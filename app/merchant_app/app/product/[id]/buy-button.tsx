"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";

// 购买按钮：POST /api/orders 建单成功 → 跳本地订单页（订单页内含去支付/收银台链接）
export function BuyButton({ productId }: { productId: number }) {
  const router = useRouter();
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
      if (orderNo) router.push(`/order/${orderNo}`);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <button
        onClick={buy}
        disabled={busy}
        className="bg-emerald-600 text-white px-6 py-2 rounded-lg disabled:opacity-50"
      >
        {busy ? "创建订单中…" : "立即购买"}
      </button>
      {error && <p className="text-red-600 mt-2 text-sm">{error}</p>}
    </div>
  );
}
