import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { parseUnits } from "viem";
import { fetchPayment, fetchTokens, type Payment, type RefundResp, type TokenMeta } from "./api";
import { PANEL_TEXT, TERMINAL_TOAST, viewOfStatus, type StatusView } from "./status";
import { copyText, fmtAmount, isValidHttpUrl, shorten } from "./util";
import { Countdown } from "./components/Countdown";
import { PayWithWallet } from "./components/PayWithWallet";
import { QrCard } from "./components/QrCard";
import { RefundPanel } from "./components/RefundPanel";
import { StatusSteps } from "./components/StatusSteps";
import { Toast, useToast } from "./components/Toast";

const POLL_MS = 3000;
const TOKEN_FETCH_GAP_MS = 15000;

export default function App() {
  const [query] = useState(() => new URLSearchParams(window.location.search));
  const payId = (query.get("pay_id") || "").trim();
  const cashierToken = (query.get("t") || "").trim();
  const redirect = (query.get("redirect") || "").trim();

  const [payment, setPayment] = useState<Payment | null>(null);
  const [view, setView] = useState<StatusView>("waiting");
  const [terminal, setTerminal] = useState<string | null>(null);
  const [netError, setNetError] = useState(false);
  const [tokens, setTokens] = useState<TokenMeta[]>([]);
  const { msg, show } = useToast();

  // 轮询：立即查一次 + 3s 间隔；命中终态停止并 toast
  const intervalRef = useRef<number | null>(null);
  useEffect(() => {
    if (!payId) return;
    const tick = async () => {
      try {
        const p = await fetchPayment(payId, cashierToken || undefined);
        setPayment(p);
        setNetError(false);
        const toastText = TERMINAL_TOAST[p.status];
        if (toastText) {
          setTerminal(p.status);
          setView(viewOfStatus(p.status));
          show(toastText);
          if (intervalRef.current !== null) {
            window.clearInterval(intervalRef.current);
            intervalRef.current = null;
          }
        } else {
          setView(viewOfStatus(p.status));
        }
      } catch {
        setNetError(true); // 后端未启动/网络异常：提示但不停轮询
      }
    };
    void tick();
    intervalRef.current = window.setInterval(tick, POLL_MS);
    return () => {
      if (intervalRef.current !== null) {
        window.clearInterval(intervalRef.current);
        intervalRef.current = null;
      }
    };
  }, [payId, cashierToken, show]);

  // token 元数据懒加载（symbol/decimals）：失败按间隔重试
  const lastTokenFetch = useRef(0);
  useEffect(() => {
    if (!payment || tokens.length > 0) return;
    const now = Date.now();
    if (now - lastTokenFetch.current < TOKEN_FETCH_GAP_MS) return;
    lastTokenFetch.current = now;
    void fetchTokens(payment.chain_id).then((list) => {
      if (list.length > 0) setTokens(list);
    });
  }, [payment, tokens.length]);

  const meta = useMemo(() => {
    if (!payment) return null;
    return (
      tokens.find((t) => t.token_addr?.toLowerCase() === payment.token?.toLowerCase()) ?? null
    );
  }, [tokens, payment]);

  // 一单锁定一币（金额按该代币计价，监听地址绑定该代币；换汇=不做）
  // → 收银台不提供换币选择，直接按订单代币展示支付控件

  // 展示名：优先 token 名（如 TokenA），其次 symbol，元数据缺失才退地址缩写
  const displayName =
    meta?.name || meta?.symbol || (payment ? shorten(payment.token, 6, 4) : "");
  const symbolTitle = meta
    ? `${meta.name ?? meta.symbol} (${meta.symbol}) · ${payment?.token ?? ""}`
    : undefined;
  const decimals = meta?.decimals ?? 18;

  const expireAt = useMemo(() => {
    if (!payment?.expire_at) return null;
    const t = new Date(payment.expire_at);
    return Number.isNaN(t.getTime()) ? null : t;
  }, [payment?.expire_at]);

  // EIP-681 ERC20 转账 URI：ethereum:{代币合约}@{chainId}/transfer?address={收款地址}&uint256={最小单位金额}
  // 钱包扫码直接预填代币/收款方/金额；amount= 形态是原生币语义（且要求 wei 单位），扫不出代币和数额
  const qrValue = useMemo(() => {
    if (!payment?.deposit_addr || !payment?.token) return "";
    const base = `ethereum:${payment.token}@${payment.chain_id}/transfer?address=${payment.deposit_addr}`;
    if (!payment.expected_amount) return base;
    let raw: string;
    try {
      raw = parseUnits(payment.expected_amount, decimals).toString();
    } catch {
      return base; // 金额格式异常：退化为无金额 URI，钱包侧手输数额
    }
    return `${base}&uint256=${raw}`;
  }, [payment?.deposit_addr, payment?.token, payment?.chain_id, payment?.expected_amount, decimals]);

  async function onCopyAddr() {
    if (!payment?.deposit_addr) {
      show("Deposit address not ready yet");
      return;
    }
    show((await copyText(payment.deposit_addr)) ? "Copied" : "Copy failed — please copy manually");
  }

  function onBack() {
    if (isValidHttpUrl(redirect)) {
      window.location.href = redirect;
    }
  }

  // 退款申请成功：轮询在终态已停，本地直接落退款状态（按钮让位于状态文案）
  function onRefunded(resp: RefundResp) {
    setPayment((prev) => (prev ? { ...prev, refundable: false, refund_status: resp.status } : prev));
  }

  // 缺参：不轮询，仅提示
  if (!payId) {
    return (
      <Shell>
        <div className="rounded-xl bg-red-500/10 px-4 py-3 text-sm text-red-300 ring-1 ring-red-400/30">
          Missing pay_id — please restart the payment from the merchant site
        </div>
      </Shell>
    );
  }

  const isTerminal = terminal !== null;
  const expiredLike = isTerminal && terminal !== "CONFIRMED";
  const isDone = view === "done";
  const isReceived = view === "received";

  return (
    <Shell>
      {/* 头部：标题 + 支付单号 */}
      <header className="space-y-1">
        <div className="flex items-center justify-between">
          <h1 className="text-base font-semibold text-slate-100">Order Payment</h1>
          <span className="rounded-full bg-slate-800/70 px-2 py-0.5 text-[10px] text-slate-400 ring-1 ring-slate-700/60">
            {payChainLabel(payment)}
          </span>
        </div>
        <p className="truncate text-[11px] text-slate-500" title={payId}>
          Payment ID <span className="font-mono text-slate-400">{payId}</span>
        </p>
      </header>

      {/* 金额区 */}
      <section className="rounded-xl bg-slate-800/40 p-4 ring-1 ring-slate-700/60">
        <p className="text-[11px] text-slate-400">Amount due</p>
        <p className="mt-1 flex items-baseline gap-2">
          <span className="text-3xl font-bold tracking-tight text-slate-50">
            {payment ? fmtAmount(payment.expected_amount) : "--"}
          </span>
          <span
            title={symbolTitle}
            className="rounded-md bg-indigo-500/15 px-2 py-0.5 text-xs font-medium text-indigo-300 ring-1 ring-indigo-400/30"
          >
            {displayName || "--"}
          </span>
        </p>
        <p className="mt-2 truncate text-[11px] text-slate-500">
          Merchant order{" "}
          <span className="font-mono text-slate-400">{payment?.merchant_order_no || "--"}</span>
        </p>
      </section>

      {isDone ? (
        // 已完成：绿色成功横幅
        <section className="rounded-xl bg-emerald-500/10 p-5 text-center ring-1 ring-emerald-400/30">
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            className="mx-auto h-10 w-10 text-emerald-400"
          >
            <circle cx="12" cy="12" r="9" />
            <path d="m8 12 3 3 5-6" />
          </svg>
          <p className="mt-2 text-sm font-semibold text-emerald-300">Payment successful</p>
          <p className="mt-1 text-[11px] text-emerald-200/60">
            Your order is complete. Thanks for your purchase!
          </p>
          {isValidHttpUrl(redirect) && (
            <button
              type="button"
              onClick={onBack}
              className="mt-3 w-full rounded-xl bg-emerald-500 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-400"
            >
              Back to merchant
            </button>
          )}
        </section>
      ) : expiredLike ? (
        // 过期/关单面板：关单单+晚付异常 → 退款面板；其余固定文案 + 返回商户
        <section className="space-y-3 rounded-xl bg-slate-800/40 p-5 text-center ring-1 ring-slate-700/60">
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            className="mx-auto h-10 w-10 text-slate-500"
          >
            <circle cx="12" cy="12" r="9" />
            <path d="m9 9 6 6" />
            <path d="m15 9-6 6" />
          </svg>
          {payment?.status === "CLOSED" && (payment.refundable || payment.refund_status) ? (
            <RefundPanel
              payment={payment}
              cashierToken={cashierToken}
              symbol={displayName}
              showToast={show}
              onRefunded={onRefunded}
            />
          ) : (
            <p className="text-xs leading-relaxed text-slate-400">
              {PANEL_TEXT[terminal] ?? PANEL_TEXT.EXPIRED}
            </p>
          )}
          {isValidHttpUrl(redirect) && (
            <button
              type="button"
              onClick={onBack}
              className="w-full rounded-xl bg-slate-700 px-4 py-2.5 text-sm font-medium text-slate-100 transition hover:bg-slate-600"
            >
              Back to merchant
            </button>
          )}
        </section>
      ) : (
        // 支付中：直接展示支付控件（倒计时 + 钱包按钮 + 二维码），代币已随订单锁定
        <section className="space-y-4">
          {isReceived && (
            <div className="rounded-lg bg-amber-500/10 px-3 py-2 text-center text-xs text-amber-300 ring-1 ring-amber-400/30">
              Transfer detected — waiting for block confirmations…
            </div>
          )}
          <Countdown expireAt={isTerminal ? null : expireAt} />
          <PayWithWallet
            payment={payment ?? EMPTY_PAYMENT}
            symbol={displayName}
            decimals={decimals}
            showToast={show}
          />
          <QrCard value={qrValue} address={payment?.deposit_addr ?? ""} onCopy={onCopyAddr} />
        </section>
      )}

      {/* 状态步骤条 */}
      <StatusSteps view={view} />

      {netError && (
        <p className="text-center text-[11px] text-amber-400/80">Network error — retrying…</p>
      )}

      <footer className="text-center text-[11px] text-slate-600">
        Please complete payment before the countdown ends. Send only the order&apos;s token on the
        shown chain
      </footer>

      <Toast msg={msg} />
    </Shell>
  );
}

function payChainLabel(payment: Payment | null): string {
  if (!payment) return "Chain --";
  return `Chain ${payment.chain_id}`;
}

const EMPTY_PAYMENT: Payment = {
  pay_id: "",
  status: "",
  merchant_order_no: "",
  expected_amount: "",
  paid_amount: "",
  deposit_addr: "",
  token: "",
  chain_id: 0,
  expire_at: null,
};

function Shell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-950 bg-[radial-gradient(60%_50%_at_50%_0%,rgba(99,102,241,0.15),transparent)] p-4">
      <main className="w-full max-w-sm space-y-4 rounded-2xl bg-slate-900/80 p-5 shadow-2xl ring-1 ring-slate-700/50 backdrop-blur">
        {children}
      </main>
    </div>
  );
}
