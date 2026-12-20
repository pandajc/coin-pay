"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

interface OrderInfo {
  order_no: string;
  product_title: string;
  amount: string;
  pay_id: string;
  pay_status: string;
  order_status: string;
  cashier_url: string;
}

// 订单状态轮询组件：3s 轮询本地订单接口（td_v3 §11.2）
export function OrderClient({ orderNo }: { orderNo: string }) {
  const [order, setOrder] = useState<OrderInfo | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      const res = await fetch(`/api/orders/${orderNo}`, { cache: "no-store" });
      if (!res.ok) {
        setError(res.status === 404 ? "订单不存在" : `HTTP ${res.status}`);
        return;
      }
      setError("");
      setOrder((await res.json()) as OrderInfo);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [orderNo]);

  useEffect(() => {
    if (!orderNo) return;
    void load();
    const timer = setInterval(load, 3000);
    return () => clearInterval(timer);
  }, [orderNo, load]);

  const paid = order?.order_status === "PAID";
  const closed = order?.order_status === "CLOSED";

  return (
    <main className="mx-auto max-w-2xl p-8">
      <h1 className="text-2xl font-bold mb-4">订单 {orderNo}</h1>
      {error && <p className="text-red-600">{error}</p>}
      {order && (
        <div className="space-y-2 border rounded-lg p-6">
          <p>商品：{order.product_title}</p>
          <p>金额：{order.amount} TokenA</p>
          <p>
            状态：
            {paid ? (
              <span className="text-emerald-600 font-bold">✅ 已支付</span>
            ) : closed ? (
              <span className="text-gray-500">已关闭</span>
            ) : (
              <span className="text-amber-600">⏳ 等待支付…（本页每 3 秒自动刷新）</span>
            )}
          </p>
          {!paid && !closed && order.cashier_url && (
            <a
              href={order.cashier_url}
              className="inline-block bg-emerald-600 text-white px-6 py-2 rounded-lg mt-2"
            >
              去支付（收银台）
            </a>
          )}
          <p className="text-gray-400 text-sm mt-4">
            <Link href="/" className="text-blue-600">
              ← 返回商城
            </Link>
          </p>
        </div>
      )}
    </main>
  );
}
