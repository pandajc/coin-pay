import type { ReactNode } from "react";
import type { StatusView } from "../status";

const STEPS: { key: StatusView; label: string; icon: ReactNode }[] = [
  {
    key: "waiting",
    label: "Waiting",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 7v5l3 2" />
      </svg>
    ),
  },
  {
    key: "received",
    label: "Confirming",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4">
        <path d="M12 3v12" />
        <path d="m7 10 5 5 5-5" />
        <path d="M5 21h14" />
      </svg>
    ),
  },
  {
    key: "done",
    label: "Completed",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4">
        <circle cx="12" cy="12" r="9" />
        <path d="m8 12 3 3 5-6" />
      </svg>
    ),
  },
  {
    key: "expired",
    label: "Expired",
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-4 w-4">
        <circle cx="12" cy="12" r="9" />
        <path d="m9 9 6 6" />
        <path d="m15 9-6 6" />
      </svg>
    ),
  },
];

// 四态步骤条：当前态高亮（完成态绿色、过期态红）
export function StatusSteps({ view }: { view: StatusView }) {
  return (
    <div className="grid grid-cols-4 gap-1">
      {STEPS.map((s) => {
        const active = s.key === view;
        const tone =
          s.key === "done" && active
            ? "text-emerald-400 ring-emerald-400/40"
            : s.key === "expired" && active
              ? "text-red-400 ring-red-400/40"
              : active
                ? "text-indigo-300 ring-indigo-400/40"
                : "text-slate-600 ring-slate-700/40";
        return (
          <div
            key={s.key}
            className={`flex flex-col items-center gap-1 rounded-lg px-1 py-2 text-[10px] ring-1 ${tone}`}
          >
            {s.icon}
            <span>{s.label}</span>
          </div>
        );
      })}
    </div>
  );
}
