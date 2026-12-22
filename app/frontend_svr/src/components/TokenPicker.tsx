import type { TokenMeta } from "../api";

interface Props {
  tokens: TokenMeta[]; // 网关登记代币（GET /api/v1/tokens；加载失败时回退仅订单代币）
  orderToken: string; // 订单锁定的支付代币（合约地址，小写比较）
  selected: string; // 当前选中合约地址
  onChange: (addr: string) => void;
  labelFor: (addr: string) => string; // 合约地址 → 展示名
}

// 支付代币单选（td_v3 §11 收银台）：展示网关支持的代币列表，默认选中订单代币。
// 一单多币=换汇（已决策不做），选中非订单代币时由父级禁用支付并提示。
export function TokenPicker({ tokens, orderToken, selected, onChange, labelFor }: Props) {
  const orderLower = orderToken.toLowerCase();
  // 元数据加载失败/为空时回退：仅展示订单代币，保证支付流程可用
  const list: TokenMeta[] =
    tokens.length > 0
      ? tokens
      : orderToken
        ? [{ token_addr: orderToken }]
        : [];

  return (
    <section className="rounded-xl bg-slate-800/40 p-4 ring-1 ring-slate-700/60">
      <p className="text-[11px] font-medium text-slate-400">Select payment token</p>
      <div className="mt-2 space-y-1.5">
        {list.map((t) => {
          const addr = t.token_addr;
          const isOrder = addr.toLowerCase() === orderLower;
          const active = selected.toLowerCase() === addr.toLowerCase();
          return (
            <label
              key={addr}
              className={`flex cursor-pointer items-center gap-3 rounded-lg px-3 py-2 text-sm ring-1 transition ${
                active
                  ? "bg-indigo-500/10 ring-indigo-400/40"
                  : "bg-slate-900/40 ring-slate-700/50 hover:bg-slate-800/60"
              }`}
            >
              <input
                type="radio"
                name="pay-token"
                value={addr}
                checked={active}
                onChange={() => onChange(addr)}
                className="h-4 w-4 shrink-0 accent-indigo-400"
              />
              <span className="min-w-0 flex-1 truncate font-medium text-slate-200">
                {labelFor(addr)}
                {t.symbol && t.name && t.symbol !== t.name ? (
                  <span className="ml-1.5 text-[11px] text-slate-500">{t.symbol}</span>
                ) : null}
              </span>
              {isOrder && (
                <span className="shrink-0 rounded-md bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-300 ring-1 ring-emerald-400/30">
                  Accepted
                </span>
              )}
            </label>
          );
        })}
      </div>
    </section>
  );
}
