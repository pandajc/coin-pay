import { useState } from "react";
import { useAccount, useSwitchChain, useWriteContract } from "wagmi";
import { waitForTransactionReceipt } from "wagmi/actions";
import { parseUnits, UserRejectedRequestError, type Address } from "viem";
import { useConnectModal } from "@rainbow-me/rainbowkit";
import { erc20Abi } from "../abi";
import { payChain, wagmiConfig } from "../chain";
import { fmtAmount, shorten } from "../util";
import type { Payment } from "../api";

interface Props {
  payment: Payment;
  symbol: string;
  decimals: number;
  showToast: (msg: string) => void;
}

function describeErr(e: unknown): string {
  if (e instanceof UserRejectedRequestError) return "Payment canceled";
  const msg = e instanceof Error ? e.message : String(e);
  if (/4001|rejected|denied/i.test(msg)) return "Payment canceled";
  return msg.length > 120 ? msg.slice(0, 120) + "…" : msg || "Payment failed, please try again";
}

// 钱包支付主按钮：未连接 → 点按弹出 RainbowKit 连接弹窗；
// 已连错链 → 自动切链；就绪 → 构造 ERC20 transfer(deposit_addr, 应付金额) 由钱包扩展签名广播
export function PayWithWallet({ payment, symbol, decimals, showToast }: Props) {
  const { address, chainId, isConnected } = useAccount();
  const { openConnectModal } = useConnectModal();
  const { switchChainAsync } = useSwitchChain();
  const { writeContractAsync } = useWriteContract();
  const [pending, setPending] = useState(false);
  const [err, setErr] = useState("");
  const [txHash, setTxHash] = useState<string | null>(null);

  const ready = Boolean(payment.deposit_addr && payment.expected_amount && payment.token);

  async function pay() {
    setErr("");
    if (!isConnected) {
      openConnectModal?.();
      return;
    }
    if (!ready) return;
    setPending(true);
    try {
      // 钱包停在别的网络：先切到收款链再转账（一次点击完成，无需二次点按）
      if (chainId !== payChain.id) {
        await switchChainAsync({ chainId: payChain.id });
      }
      const value = parseUnits(payment.expected_amount, decimals);
      const hash = await writeContractAsync({
        address: payment.token as Address,
        abi: erc20Abi,
        functionName: "transfer",
        args: [payment.deposit_addr as Address, value],
      });
      setTxHash(hash);
      showToast("Transaction submitted — waiting for on-chain confirmation…");
      // 等回执仅用于提示；订单状态以 3s 轮询为准
      void waitForTransactionReceipt(wagmiConfig, { hash }).then(
        () => showToast("Transaction on-chain — waiting for gateway confirmation…"),
        () => {},
      );
    } catch (e) {
      setErr(describeErr(e));
    } finally {
      setPending(false);
    }
  }

  const label = pending
    ? "Waiting for wallet…"
    : !isConnected
      ? "Pay with wallet"
      : chainId !== payChain.id
        ? `Switch to ${payChain.name} & pay`
        : `Pay ${fmtAmount(payment.expected_amount)} ${symbol}`;

  return (
    <div className="space-y-2">
      <button
        type="button"
        onClick={pay}
        disabled={pending || !ready}
        className="w-full rounded-xl bg-gradient-to-r from-indigo-500 to-violet-500 px-4 py-3 text-sm font-semibold text-white shadow-lg shadow-indigo-900/40 transition hover:from-indigo-400 hover:to-violet-400 active:scale-[0.99] disabled:cursor-not-allowed disabled:opacity-50"
      >
        {label}
      </button>

      {isConnected && address && (
        <p className="text-center text-[11px] text-slate-400">
          Connected <span className="font-mono text-slate-300">{shorten(address, 6, 4)}</span>
        </p>
      )}

      {txHash && (
        <p
          className="truncate text-center font-mono text-[11px] text-emerald-300/80"
          title={txHash}
        >
          Tx hash {txHash}
        </p>
      )}

      {err && <p className="text-center text-xs text-red-400">{err}</p>}

      <p className="text-center text-[11px] text-slate-500">
        Your wallet will send {fmtAmount(payment.expected_amount)} {symbol} to the deposit address
        (gas estimated by your wallet)
      </p>
    </div>
  );
}
