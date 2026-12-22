import { useEffect, useState } from "react";
import { pad2 } from "../util";

// 基于 expire_at 的 mm:ss 倒计时；无过期时间不渲染
export function Countdown({ expireAt }: { expireAt: Date | null }) {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!expireAt) return;
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [expireAt]);

  if (!expireAt) return null;
  const remainMs = expireAt.getTime() - now;
  if (remainMs <= 0) {
    return (
      <div className="rounded-lg bg-red-500/10 px-3 py-1.5 text-center text-xs font-medium text-red-300 ring-1 ring-red-400/30">
        Expired — waiting for the order to close…
      </div>
    );
  }
  const totalSec = Math.floor(remainMs / 1000);
  return (
    <div className="rounded-lg bg-indigo-500/10 px-3 py-1.5 text-center text-xs text-indigo-200 ring-1 ring-indigo-400/30">
      Time left{" "}
      <span className="font-mono font-semibold">
        {pad2(Math.floor(totalSec / 60))}:{pad2(totalSec % 60)}
      </span>
    </div>
  );
}
