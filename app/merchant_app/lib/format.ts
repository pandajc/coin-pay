// numeric(36,18) 金额 → 人类可读展示：固定 2 位小数（"9.900000..." → "9.90"）
// 仅用于展示；下单传给网关的金额保持原始字符串
export function fmtAmount(raw: string): string {
  const n = Number(raw);
  if (!Number.isFinite(n)) return "0.00";
  return n.toFixed(2);
}
