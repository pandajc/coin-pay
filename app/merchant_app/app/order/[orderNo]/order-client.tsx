"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { fmtAmount } from "@/lib/format";

interface OrderInfo {
  order_no: string;
  product_title: string;
  amount: string;
  pay_id: string;
  expire_at: string;
  pay_status: string;
  order_status: string;
  cashier_url: string;
}

const STEPS = ["Order placed", "Payment", "Confirmation", "Done"] as const;

const pad2 = (n: number): string => (n < 10 ? "0" : "") + n;

// 订单状态轮询组件：3s 轮询本地订单接口（td_v3 §11.2）
export function OrderClient({ orderNo }: { orderNo: string }) {
  const [order, setOrder] = useState<OrderInfo | null>(null);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState("");
  const [now, setNow] = useState(() => Date.now());
  const [canceling, setCanceling] = useState(false);
  const [cancelError, setCancelError] = useState("");

  // 倒计时每秒走针（与 3s 轮询独立）
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);

  const load = useCallback(async () => {
    try {
      const res = await fetch(`/api/orders/${orderNo}`, { cache: "no-store" });
      if (!res.ok) {
        setError(res.status === 404 ? "Order not found" : `HTTP ${res.status}`);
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

  async function copy(text: string) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      setCopied(text);
      setTimeout(() => setCopied(""), 1500);
    } catch {
      // 剪贴板不可用（非安全上下文）：忽略，字段可手动选中复制
    }
  }

  // 取消订单：POST 本地代理 → 网关取消支付单 → 轮询自动刷新到 CANCELED
  async function cancelOrder() {
    if (canceling) return;
    if (!window.confirm("Cancel this order? The payment address will stop accepting payments.")) return;
    setCanceling(true);
    setCancelError("");
    try {
      const res = await fetch(`/api/orders/${orderNo}`, { method: "POST" });
      if (!res.ok) {
        const body = (await res.json().catch(() => ({}))) as { error?: string };
        setCancelError(body.error ?? `HTTP ${res.status}`);
        return;
      }
      await load();
    } catch (e) {
      setCancelError(e instanceof Error ? e.message : String(e));
    } finally {
      setCanceling(false);
    }
  }

  if (error && !order) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-16 text-center sm:px-6">
        <p className="text-sm text-red-600">{error}</p>
        <Link href="/" className="mt-4 inline-block text-sm text-indigo-600 hover:underline">
          ← Back to home
        </Link>
      </div>
    );
  }

  if (!order) {
    return (
      <div className="mx-auto max-w-2xl px-4 py-16 sm:px-6">
        <div className="h-64 animate-pulse rounded-2xl bg-slate-200/60" aria-label="Loading" />
      </div>
    );
  }

  const paid = order.order_status === "PAID";
  const closed = order.order_status === "CLOSED";
  const canceled = order.order_status === "CANCELED";
  const detecting = !paid && !closed && !canceled && (order.pay_status === "DETECTED" || order.pay_status === "CONFIRMING");

  // 去收银台：附 redirect=本订单页，支付完成后收银台 "Back to merchant" 回跳到这里
  // （订单数据由客户端轮询带回，渲染时已在浏览器环境）
  const cashierHref = useMemo(() => {
    if (!order.cashier_url) return "";
    try {
      const u = new URL(order.cashier_url);
      u.searchParams.set("redirect", window.location.href);
      return u.toString();
    } catch {
      return order.cashier_url;
    }
  }, [order.cashier_url]);

  // 剩余支付时间：与支付单同一窗口（expire_at 建单时由网关带回）
  const expireMs = order.expire_at ? new Date(order.expire_at).getTime() : null;
  const remainSec = expireMs !== null && !Number.isNaN(expireMs) ? Math.max(0, Math.floor((expireMs - now) / 1000)) : null;
  const expired = remainSec !== null && remainSec <= 0;

  // 步骤条进度：已支付=全绿；检测到转账=第3步；未支付=第2步；关闭=灰
  const currentStep = paid ? 4 : detecting ? 3 : 2;

  return (
    <div className="mx-auto max-w-2xl px-4 py-8 sm:px-6 sm:py-12">
      {/* 状态横幅 */}
      <section
        className={`rounded-2xl p-6 ring-1 ${
          paid
            ? "bg-emerald-50 ring-emerald-200"
            : closed
              ? "bg-slate-100 ring-slate-200"
              : canceled
                ? "bg-rose-50 ring-rose-200"
                : "bg-amber-50 ring-amber-200"
        }`}
      >
        <div className="flex items-center gap-4">
          <span
            className={`flex h-12 w-12 shrink-0 items-center justify-center rounded-full text-white ${
              paid ? "bg-emerald-500" : closed ? "bg-slate-400" : canceled ? "bg-rose-500" : "bg-amber-500"
            }`}
          >
            {paid ? (
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" className="h-6 w-6" aria-hidden="true">
                <path d="m5 13 4 4L19 7" />
              </svg>
            ) : canceled ? (
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-6 w-6" aria-hidden="true">
                <path d="M6 6l12 12" />
                <path d="M18 6 6 18" />
              </svg>
            ) : closed ? (
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-6 w-6" aria-hidden="true">
                <path d="m9 9 6 6" />
                <path d="m15 9-6 6" />
              </svg>
            ) : (
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-6 w-6" aria-hidden="true">
                <circle cx="12" cy="12" r="9" />
                <path d="M12 7v5l3 2" />
              </svg>
            )}
          </span>
          <div>
            <h1 className="text-lg font-bold text-slate-900">
              {paid ? "Payment successful — order complete" : canceled ? "Order canceled" : closed ? "Order closed" : "Awaiting payment"}
            </h1>
            <p className="mt-0.5 text-sm text-slate-500">
              {paid
                ? "Your payment has been confirmed. Thanks for your purchase!"
                : canceled
                  ? "This order was canceled before payment"
                  : closed
                    ? "This order wasn't paid before it expired"
                    : detecting
                      ? "Payment detected — waiting for confirmation…"
                      : "Complete the payment at checkout — this page updates automatically"}
            </p>
          </div>
        </div>

        {/* 倒计时（未支付且已知过期时间才显示） */}
        {!paid && !closed && !canceled && remainSec !== null && (
          <div
            className={`mt-4 rounded-lg px-3 py-2 text-center text-xs ring-1 ${
              expired
                ? "bg-red-50 text-red-500 ring-red-200"
                : "bg-white/70 text-slate-600 ring-slate-200"
            }`}
          >
            {expired ? (
              "Expired — waiting for the order to close…"
            ) : (
              <>
                Time left{" "}
                <span className="font-mono font-semibold">
                  {pad2(Math.floor(remainSec / 60))}:{pad2(remainSec % 60)}
                </span>
              </>
            )}
          </div>
        )}

        {/* 步骤条 */}
        <ol className="mt-6 grid grid-cols-4">
          {STEPS.map((s, i) => {
            const n = i + 1;
            const done = n < currentStep;
            const now = n === currentStep;
            return (
              <li key={s} className="relative flex flex-col items-center gap-1.5">
                {n > 1 && (
                  <span
                    aria-hidden="true"
                    className={`absolute right-1/2 top-2.5 -z-0 h-0.5 w-full ${
                      done || now ? "bg-indigo-400" : "bg-slate-200"
                    }`}
                  />
                )}
                <span
                  className={`relative z-10 flex h-5 w-5 items-center justify-center rounded-full text-[10px] font-semibold ring-2 ${
                    done
                      ? "bg-indigo-500 text-white ring-indigo-200"
                      : now
                        ? paid
                          ? "bg-emerald-500 text-white ring-emerald-200"
                          : "bg-amber-500 text-white ring-amber-200"
                        : "bg-white text-slate-400 ring-slate-200"
                  }`}
                >
                  {done ? "✓" : n}
                </span>
                <span className={`text-[10px] sm:text-xs ${now ? "font-semibold text-slate-700" : "text-slate-400"}`}>
                  {s}
                </span>
              </li>
            );
          })}
        </ol>
      </section>

      {/* 订单信息 */}
      <section className="mt-5 rounded-2xl border border-slate-200 bg-white p-5">
        <h2 className="text-sm font-semibold text-slate-900">Order info</h2>
        <dl className="mt-3 space-y-2.5 text-sm">
          <div className="flex items-start justify-between gap-4">
            <dt className="shrink-0 text-slate-400">Product</dt>
            <dd className="font-medium text-slate-700">{order.product_title}</dd>
          </div>
          <div className="flex items-baseline justify-between gap-4">
            <dt className="shrink-0 text-slate-400">Amount</dt>
            <dd className="font-bold text-emerald-600">
              {fmtAmount(order.amount)} <span className="text-xs font-medium">TokenA</span>
            </dd>
          </div>
          <Row label="Order No." value={order.order_no} copied={copied === order.order_no} onCopy={() => copy(order.order_no)} />
          {order.pay_id && (
            <Row label="Payment ID" value={order.pay_id} copied={copied === order.pay_id} onCopy={() => copy(order.pay_id)} />
          )}
        </dl>

        {error && <p className="mt-3 text-xs text-amber-600">Status refresh failed ({error}) — retrying…</p>}
        {cancelError && <p className="mt-3 text-xs text-red-600">Cancel failed: {cancelError}</p>}
        {!paid && !closed && !canceled && (
          <p className="mt-3 text-xs text-slate-400">
            This page auto-refreshes every 3 seconds — no action needed
          </p>
        )}
      </section>

      {/* 操作区 */}
      <div className="mt-5 flex flex-col gap-3 sm:flex-row">
        {!paid && !closed && !canceled && cashierHref && (
          <a
            href={cashierHref}
            className="flex flex-1 items-center justify-center gap-2 rounded-xl bg-gradient-to-r from-indigo-500 to-violet-500 px-6 py-3 text-sm font-semibold text-white shadow-lg shadow-indigo-500/25 transition hover:from-indigo-400 hover:to-violet-400 active:scale-[0.99]"
          >
            Proceed to payment
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4" aria-hidden="true">
              <path d="M5 12h14" />
              <path d="m13 6 6 6-6 6" />
            </svg>
          </a>
        )}
        {!paid && !closed && !canceled && order.pay_id && (
          <button
            type="button"
            onClick={cancelOrder}
            disabled={canceling}
            className="flex flex-1 items-center justify-center rounded-xl border border-rose-200 bg-white px-6 py-3 text-sm font-medium text-rose-600 transition hover:border-rose-300 hover:bg-rose-50 disabled:cursor-not-allowed disabled:opacity-60"
          >
            {canceling ? "Canceling…" : "Cancel order"}
          </button>
        )}
        <Link
          href="/"
          className="flex flex-1 items-center justify-center rounded-xl border border-slate-200 bg-white px-6 py-3 text-sm font-medium text-slate-600 transition hover:border-slate-300 hover:bg-slate-50"
        >
          {paid || closed || canceled ? "Continue shopping" : "Back to store"}
        </Link>
      </div>
    </div>
  );
}

function Row({
  label,
  value,
  copied,
  onCopy,
}: {
  label: string;
  value: string;
  copied: boolean;
  onCopy: () => void;
}) {
  return (
    <div className="flex items-start justify-between gap-4">
      <dt className="shrink-0 text-slate-400">{label}</dt>
      <dd className="flex min-w-0 items-center gap-2">
        <code className="truncate font-mono text-xs text-slate-600" title={value}>
          {value}
        </code>
        <button
          type="button"
          onClick={onCopy}
          className="shrink-0 rounded-md bg-slate-100 px-2 py-0.5 text-[10px] text-slate-500 transition hover:bg-slate-200"
        >
          {copied ? "Copied" : "Copy"}
        </button>
      </dd>
    </div>
  );
}
