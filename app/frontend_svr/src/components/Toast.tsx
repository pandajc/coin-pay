import { useCallback, useRef, useState } from "react";

const TOAST_MS = 2500;

export function useToast() {
  const [msg, setMsg] = useState<string | null>(null);
  const timer = useRef<number | null>(null);
  const show = useCallback((m: string) => {
    setMsg(m);
    if (timer.current !== null) clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setMsg(null), TOAST_MS);
  }, []);
  return { msg, show };
}

export function Toast({ msg }: { msg: string | null }) {
  return (
    <div
      role="status"
      aria-live="polite"
      className={`pointer-events-none fixed inset-x-0 bottom-10 z-50 flex justify-center transition-opacity duration-200 ${
        msg ? "opacity-100" : "opacity-0"
      }`}
    >
      <span className="rounded-full bg-slate-800/95 px-4 py-2 text-sm text-slate-100 shadow-lg ring-1 ring-slate-600/60">
        {msg ?? ""}
      </span>
    </div>
  );
}
