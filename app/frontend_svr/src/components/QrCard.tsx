import { useEffect, useRef, useState } from "react";
import QRCode from "qrcode";
import { shorten } from "../util";

interface Props {
  value: string; // 二维码内容：ethereum:{deposit_addr}?amount=...
  address: string; // 收款地址文本
  onCopy: () => void;
}

// 收款二维码：qrcode 库本地打包（不再依赖 CDN，加载失败即降级为纯地址展示）
export function QrCard({ value, address, onCopy }: Props) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas || !value) return;
    setFailed(false);
    QRCode.toCanvas(canvas, value, {
      width: 176,
      margin: 1,
      color: { dark: "#0f172a", light: "#ffffff" },
      errorCorrectionLevel: "M",
    }).catch(() => setFailed(true));
  }, [value]);

  return (
    <section className="rounded-xl bg-slate-800/40 p-4 ring-1 ring-slate-700/60">
      <div className="flex justify-center">
        <div className="rounded-lg bg-white p-2">
          {address && !failed ? (
            <canvas ref={canvasRef} width={176} height={176} aria-label="Deposit address QR code" />
          ) : (
            <div
              className="flex h-[176px] w-[176px] items-center justify-center rounded bg-slate-100 px-3 text-center text-xs text-slate-400"
              aria-label="QR code unavailable"
            >
              {address ? "QR code unavailable — copy the address to pay" : "Waiting for deposit address…"}
            </div>
          )}
        </div>
      </div>

      <p className="mt-3 text-xs text-slate-400">Deposit address</p>
      <div className="mt-1 flex items-center gap-2">
        <code className="min-w-0 flex-1 truncate font-mono text-xs text-slate-200" title={address}>
          {address ? shorten(address) : "--"}
        </code>
        <button
          type="button"
          onClick={onCopy}
          disabled={!address}
          className="shrink-0 rounded-lg bg-slate-700 px-2.5 py-1 text-xs text-slate-100 transition hover:bg-slate-600 disabled:cursor-not-allowed disabled:opacity-40"
        >
          Copy
        </button>
      </div>
      <p className="mt-2 text-center text-[11px] text-slate-500">
        Scan with a mobile wallet to prefill the transfer. If your wallet only fills the address,
        send the exact amount shown above to it
      </p>
    </section>
  );
}
