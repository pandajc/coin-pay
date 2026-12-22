export function pad2(n: number): string {
  return (n < 10 ? "0" : "") + n;
}

// 金额展示：固定 2 位小数（"9.900000..." → "9.90"）
// 仅用于展示；二维码内容与转账金额保持原始全精度 expected_amount
export function fmtAmount(raw: string): string {
  const n = Number(raw);
  return Number.isFinite(n) && raw !== "" ? n.toFixed(2) : raw;
}

export function shorten(s: string, head = 6, tail = 4): string {
  if (!s) return "";
  return s.length <= head + tail + 2 ? s : `${s.slice(0, head)}…${s.slice(-tail)}`;
}

// 仅放行 http/https，防 javascript: 等协议注入（返回商户回跳地址）
export function isValidHttpUrl(raw: string): boolean {
  try {
    const u = new URL(raw, window.location.href);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

// 剪贴板：优先 clipboard API，非安全上下文降级 execCommand
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // 落到降级方案
    }
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "readonly");
    ta.style.position = "fixed";
    ta.style.left = "-9999px";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}
