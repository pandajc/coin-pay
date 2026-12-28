import { useState } from "react";
import { useAccount, useSignTypedData, useSwitchChain } from "wagmi";
import { UserRejectedRequestError, type Address } from "viem";
import { useConnectModal } from "@rainbow-me/rainbowkit";
import { submitRefund, type Payment, type RefundResp } from "../api";
import { REFUND_DOMAIN, REFUND_TYPES, buildRefundMessage } from "../refund";
import { fmtAmount, shorten } from "../util";

interface Props {
  payment: Payment;
  cashierToken: string;
  symbol: string;
  showToast: (msg: string) => void;
  // 提交成功后回传（父组件刷新支付单，按钮让位于退款状态文案）
  onRefunded: (resp: RefundResp) => void;
}

function describeErr(e: unknown): string {
  if (e instanceof UserRejectedRequestError) return "Signature canceled";
  const msg = e instanceof Error ? e.message : String(e);
  if (/4001|rejected|denied/i.test(msg)) return "Signature canceled";
  return msg.length > 120 ? msg.slice(0, 120) + "…" : msg || "Refund request failed";
}

// 退款状态文案（refund_tab 状态机：PENDING→SENDING→CONFIRMED，FAILED 转人工）
const REFUND_STATUS_TEXT: Record<string, string> = {
  PENDING: "Refund requested — awaiting gateway processing",
  SENDING: "Refund transaction sent — waiting for on-chain confirmation",
  CONFIRMED: "Refunded — the payment has been returned to your wallet",
  FAILED: "Refund failed — please contact merchant support",
};

// 晚付异常退款面板：订单 CLOSED 后扫链才发现的付款，在充值地址释放前可原路退回。
// 用户连接钱包（须为原支付钱包）→ EIP-712 签名退款参数 → 提交收银台退款接口
export function RefundPanel({ payment, cashierToken, symbol, showToast, onRefunded }: Props) {
  const { address, chainId, isConnected } = useAccount();
  const { openConnectModal } = useConnectModal();
  const { switchChainAsync } = useSwitchChain();
  const { signTypedDataAsync } = useSignTypedData();
  const [pending, setPending] = useState(false);
  const [err, setErr] = useState("");

  async function requestRefund() {
    setErr("");
    if (!isConnected || !address) {
      openConnectModal?.();
      return;
    }
    if (!payment.merchant_id) {
      setErr("Missing merchant info for refund signing");
      return;
    }
    setPending(true);
    try {
      // 签名域绑定支付链：钱包停在别的网络先切过去
      if (chainId !== payment.chain_id) {
        await switchChainAsync({ chainId: payment.chain_id });
      }
      const message = buildRefundMessage(payment, address as Address);
      const signature = await signTypedDataAsync({
        domain: { ...REFUND_DOMAIN, chainId: BigInt(payment.chain_id) },
        types: REFUND_TYPES,
        primaryType: "CoinPayRefund",
        message,
      });
      const resp = await submitRefund(
        payment.pay_id,
        {
          merchant_id: payment.merchant_id,
          merchant_order_no: message.merchantOrderId,
          payer: address as Address,
          nonce: message.nonce.toString(),
          timestamp: message.timestamp.toString(),
          coin_pay_refund: true,
          signature,
        },
        cashierToken || undefined,
      );
      showToast("Refund requested");
      onRefunded(resp);
    } catch (e) {
      setErr(describeErr(e));
    } finally {
      setPending(false);
    }
  }

  // 已有申请：展示退款状态机文案（不再出按钮）
  if (payment.refund_status) {
    const text = REFUND_STATUS_TEXT[payment.refund_status] ?? `Refund status: ${payment.refund_status}`;
    const done = payment.refund_status === "CONFIRMED";
    const failed = payment.refund_status === "FAILED";
    return (
      <div
        className={`rounded-xl p-4 text-center ring-1 ${
          done
            ? "bg-emerald-500/10 text-emerald-300 ring-emerald-400/30"
            : failed
              ? "bg-red-500/10 text-red-300 ring-red-400/30"
              : "bg-indigo-500/10 text-indigo-300 ring-indigo-400/30"
        }`}
      >
        <p className="text-xs font-medium">{text}</p>
        <p className="mt-1 text-[11px] opacity-70">
          {fmtAmount(payment.paid_amount || payment.expected_amount)} {symbol} · to{" "}
          {shorten(payment.deposit_addr || "", 6, 4)}
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-2">
      <div className="rounded-xl bg-amber-500/10 px-3 py-2.5 text-left text-[11px] leading-relaxed text-amber-300 ring-1 ring-amber-400/30">
        <p className="font-semibold">Payment received after this order closed</p>
        <p className="mt-0.5 text-amber-200/70">
          {fmtAmount(payment.paid_amount || payment.expected_amount)} {symbol} can be refunded to
          your wallet before the deposit address is recycled.
        </p>
      </div>
      <button
        type="button"
        onClick={requestRefund}
        disabled={pending}
        className="w-full rounded-xl bg-gradient-to-r from-amber-500 to-orange-500 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-amber-500/25 transition enabled:hover:from-amber-400 enabled:hover:to-orange-400 disabled:cursor-not-allowed disabled:opacity-50"
      >
        {pending ? "Waiting for wallet…" : !isConnected ? "Connect wallet & request refund" : "Request refund"}
      </button>
      {isConnected && address && (
        <p className="text-center text-[11px] text-slate-400">
          Sign with <span className="font-mono text-slate-300">{shorten(address, 6, 4)}</span> (must
          be the paying wallet)
        </p>
      )}
      {err && <p className="text-center text-xs text-red-400">{err}</p>}
    </div>
  );
}
