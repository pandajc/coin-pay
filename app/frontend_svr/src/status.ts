export type StatusView = "waiting" | "received" | "done" | "expired";

// 后端 status → 页面四态：
// CREATED / WAITING_PAYMENT → 等待支付；DETECTED / CONFIRMING → 已收到待确认；
// CONFIRMED → 已完成；EXPIRED / CLOSED / CANCELED → 已过期面板
const VIEW_BY_STATUS: Record<string, StatusView> = {
  CREATED: "waiting",
  WAITING_PAYMENT: "waiting",
  DETECTED: "received",
  CONFIRMING: "received",
  CONFIRMED: "done",
  EXPIRED: "expired",
  CLOSED: "expired",
  CANCELED: "expired",
};

export function viewOfStatus(status?: string): StatusView {
  return (status && VIEW_BY_STATUS[status]) || "waiting";
}

// 终态 toast（key 集合即终态判定）
export const TERMINAL_TOAST: Record<string, string> = {
  CONFIRMED: "Payment successful",
  EXPIRED: "Order expired",
  CLOSED: "Order closed",
  CANCELED: "Order canceled",
};

// 终态面板固定文案（EXPIRED 为规格固定文案，不可改动）
export const PANEL_TEXT: Record<string, string> = {
  EXPIRED: "This order has expired. If you already paid, please contact merchant support with your transaction hash",
  CLOSED: "This order has been closed. If you already paid, please contact merchant support with your transaction hash",
  CANCELED: "This order has been canceled. If you already paid, please contact merchant support with your transaction hash",
};
