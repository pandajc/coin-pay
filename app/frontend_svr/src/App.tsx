import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { fetchPayment, fetchTokens, type Payment, type TokenMeta } from "./api";
import { PANEL_TEXT, TERMINAL_TOAST, viewOfStatus, type StatusView } from "./status";
import { copyText, fmtAmount, isValidHttpUrl, shorten } from "./util";
import { Countdown } from "./components/Countdown";
import { PayWithWallet } from "./components/PayWithWallet";
import { QrCard } from "./components/QrCard";
import { StatusSteps } from "./components/StatusSteps";
import { TokenPicker } from "./components/TokenPicker";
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
  const [selectedToken, setSelectedToken] = useState(""); // 单选（合约地址；空=跟随订单代币）
  const [payRevealed, setPayRevealed] = useState(false); // 选币确认后才展示钱包/二维码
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

  // 单选与订单代币一致性：一单多币=换汇（不做），非订单代币禁用支付
  const effSelected = selectedToken || payment?.token || "";
  const isOrderToken =
    !!payment && effSelected.toLowerCase() === (payment.token ?? "").toLowerCase();
  const labelFor = (addr: string): string => {
    const m = tokens.find((t) => t.token_addr?.toLowerCase() === addr.toLowerCase());
    return m?.name || m?.symbol || shorten(addr, 6, 4);
  };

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

  const qrValue = useMemo(() => {
    if (!payment?.deposit_addr) return "";
    const amount = payment.expected_amount || "";
    return `ethereum:${payment.deposit_addr}${amount ? `?amount=${amount}` : ""}`;
  }, [payment?.deposit_addr, payment?.expected_amount]);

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
        </section>
      ) : expiredLike ? (
        // 过期/关单面板：固定文案 + 返回商户（有 redirect 才显示按钮）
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
          <p className="text-xs leading-relaxed text-slate-400">
            {PANEL_TEXT[terminal] ?? PANEL_TEXT.EXPIRED}
          </p>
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
        // 支付中：选币 → 支付按钮 →（确认后）倒计时 + 钱包按钮 + 二维码
        <section className="space-y-4">
          {isReceived && (
            <div className="rounded-lg bg-amber-500/10 px-3 py-2 text-center text-xs text-amber-300 ring-1 ring-amber-400/30">
              Transfer detected — waiting for block confirmations…
            </div>
          )}
          <TokenPicker
            tokens={tokens}
            orderToken={payment?.token ?? ""}
            selected={effSelected}
            onChange={(addr) => {
              setSelectedToken(addr);
              setPayRevealed(false); // 换选代币回到未确认态
            }}
            labelFor={labelFor}
          />
          {payRevealed ? (
            <>
              <Countdown expireAt={isTerminal ? null : expireAt} />
              <PayWithWallet
                payment={payment ?? EMPTY_PAYMENT}
                symbol={displayName}
                decimals={decimals}
                showToast={show}
              />
              <QrCard value={qrValue} address={payment?.deposit_addr ?? ""} onCopy={onCopyAddr} />
            </>
          ) : (
            <div className="space-y-2">
              {!isOrderToken && (
                <div className="rounded-lg bg-amber-500/10 px-3 py-2 text-center text-xs text-amber-300 ring-1 ring-amber-400/30">
                  This order accepts{" "}
                  <span className="font-semibold">{displayName || "the listed token"}</span> only
                </div>
              )}
              <button
                type="button"
                onClick={() => setPayRevealed(true)}
                disabled={!isOrderToken}
                className="w-full rounded-xl bg-gradient-to-r from-indigo-500 to-violet-500 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-indigo-500/25 transition enabled:hover:from-indigo-400 enabled:hover:to-violet-400 disabled:cursor-not-allowed disabled:opacity-50"
              >
                Pay with {labelFor(effSelected)}
              </button>
            </div>
          )}
        </section>
      )}

      {/* 状态步骤条 */}
      <StatusSteps view={view} />

      {netError && (
        <p className="text-center text-[11px] text-amber-400/80">Network error — retrying…</p>
      )}

      <footer className="text-center text-[11px] text-slate-600">
        Please complete payment before the countdown ends. Only the selected chain and token are
        accepted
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
