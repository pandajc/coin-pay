"use strict";

/*
 * 收银台前端逻辑（原生 JS，零框架、零构建）
 * 职责：解析 URL 参数 → 立即查询 + 3s 轮询订单 → 按 status 渲染四态
 *       → 倒计时（expire_at）→ 复制地址 / 原生 toast 提示
 * 不使用 eval；全部纯 DOM 操作（textContent / classList），不拼 HTML。
 */

// 后端 API 基地址：生产环境改同域反代相对路径（nginx 将 /api 反代到 api_svr，此处置为 ""）
var API_BASE = "http://localhost:8081";
var POLL_INTERVAL_MS = 3000; // 轮询间隔：3s
var COUNTDOWN_TICK_MS = 1000; // 倒计时刷新：每秒
var QR_SIZE = 180; // 二维码边长
var TOAST_DURATION_MS = 2500; // toast 停留时长

/* 终态集合：命中即 clearInterval 停止轮询并 toast */
var TERMINAL_STATUSES = { CONFIRMED: 1, EXPIRED: 1, CLOSED: 1, CANCELED: 1 };

/* 后端 status → 页面四态（waiting / received / done / expired）
 * CREATED、WAITING_PAYMENT：地址已绑定、等待用户转账 → 等待支付
 * DETECTED / CONFIRMING：预留中间态（已检测到转账、确认数未达标） → 已收到待确认
 * CONFIRMED → 已完成；EXPIRED / CLOSED / CANCELED → 已过期面板 */
var STATUS_VIEW = {
  CREATED: "waiting",
  WAITING_PAYMENT: "waiting",
  DETECTED: "received",
  CONFIRMING: "received",
  CONFIRMED: "done",
  EXPIRED: "expired",
  CLOSED: "expired",
  CANCELED: "expired"
};

/* 终态进入面板的文案（EXPIRED 为规格固定文案，不可改动） */
var PANEL_TEXT = {
  EXPIRED: "订单已过期。若您已转账，请联系商家客服并提供交易哈希",
  CLOSED: "订单已关闭。若您已转账，请联系商家客服并提供交易哈希",
  CANCELED: "订单已取消。若您已转账，请联系商家客服并提供交易哈希"
};

/* 终态 toast 文案 */
var TERMINAL_TOAST = {
  CONFIRMED: "支付成功",
  EXPIRED: "订单已过期",
  CLOSED: "订单已关闭",
  CANCELED: "订单已取消"
};

var els = {};
var state = {
  payId: "",
  redirect: "",
  amount: "",
  depositAddr: "",
  expireAt: null, // Date | null
  terminal: false,
  pollTimer: null,
  tickTimer: null
};
var toastTimer = null;

function $(id) {
  return document.getElementById(id);
}

function show(el) {
  el.classList.remove("hidden");
}

function hide(el) {
  el.classList.add("hidden");
}

function pad2(n) {
  return (n < 10 ? "0" : "") + n;
}

/* 字段安全写文本：null / undefined / 空串回退到默认占位 */
function setText(el, value, fallback) {
  if (value === null || value === undefined || value === "") {
    el.textContent = fallback;
  } else {
    el.textContent = String(value);
  }
}

function cacheEls() {
  els.payId = $("pay-id");
  els.expectedAmount = $("expected-amount");
  els.token = $("token");
  els.chainId = $("chain-id");
  els.merchantOrderNo = $("merchant-order-no");
  els.payBox = $("pay-box");
  els.qrCanvas = $("qr-canvas");
  els.depositAddr = $("deposit-addr");
  els.copyBtn = $("copy-btn");
  els.expiredPanel = $("expired-panel");
  els.expiredText = $("expired-text");
  els.backBtn = $("back-btn");
  els.countdown = $("countdown");
  els.countdownTime = $("countdown-time");
  els.errorTip = $("error-tip");
  els.toast = $("toast");
  els.statusViews = {
    waiting: $("status-waiting"),
    received: $("status-received"),
    done: $("status-done"),
    expired: $("status-expired")
  };
}

/* ---------------- 轮询 ---------------- */

function startPolling() {
  fetchPayment(); // 立即查询一次
  state.pollTimer = setInterval(fetchPayment, POLL_INTERVAL_MS);
}

function stopPolling() {
  if (state.pollTimer !== null) {
    clearInterval(state.pollTimer);
    state.pollTimer = null;
  }
}

async function fetchPayment() {
  var url = API_BASE + "/api/v1/cashier/payments/" + encodeURIComponent(state.payId);
  try {
    var res = await fetch(url, { headers: { Accept: "application/json" } });
    if (!res.ok) {
      throw new Error("HTTP " + res.status);
    }
    var data = await res.json();
    onPaymentData(data);
  } catch (err) {
    // 后端未启动 / 网络异常 / 非 2xx：提示但不停止轮询
    els.errorTip.textContent = "网络异常，继续重试中…";
    show(els.errorTip);
  }
}

function onPaymentData(data) {
  hide(els.errorTip); // 查询恢复，清除异常提示
  if (!data || typeof data !== "object") {
    return;
  }

  // 基础字段渲染
  setText(els.expectedAmount, data.expected_amount, "--");
  state.amount = data.expected_amount === null || data.expected_amount === undefined ? "" : String(data.expected_amount);
  setText(els.token, data.token, "");
  setText(els.chainId, data.chain_id, "--");
  setText(els.merchantOrderNo, data.merchant_order_no, "--");

  // 收款地址：变化时刷新文本与二维码
  var addr = data.deposit_addr;
  if (addr && String(addr) !== state.depositAddr) {
    state.depositAddr = String(addr);
    setText(els.depositAddr, state.depositAddr, "--");
    renderQr();
  }

  // 过期时间：有效才启动倒计时
  if (data.expire_at) {
    var t = new Date(data.expire_at);
    if (!isNaN(t.getTime())) {
      state.expireAt = t;
      if (!state.terminal) {
        show(els.countdown);
        startCountdown();
      }
    }
  }

  // 状态渲染：终态停轮询，非终态持续刷新
  var status = data.status;
  if (status && TERMINAL_STATUSES[status]) {
    enterTerminal(status);
  } else {
    renderStatusView(STATUS_VIEW[status] || "waiting");
  }
}

/* ---------------- 状态渲染 ---------------- */

function renderStatusView(view) {
  var names = ["waiting", "received", "done", "expired"];
  for (var i = 0; i < names.length; i++) {
    if (names[i] === view) {
      els.statusViews[names[i]].classList.add("active");
    } else {
      els.statusViews[names[i]].classList.remove("active");
    }
  }
}

/* 终态处理：停轮询 + toast；CONFIRMED 走完成态，其余进过期面板 */
function enterTerminal(status) {
  state.terminal = true;
  stopPolling();
  stopCountdown();
  hide(els.countdown);
  toast(TERMINAL_TOAST[status] || "订单已结束");

  if (status === "CONFIRMED") {
    renderStatusView("done");
    return;
  }

  // EXPIRED / CLOSED / CANCELED：显示固定文案面板（EXPIRED 用规格固定文案）
  renderStatusView("expired");
  hide(els.payBox);
  els.expiredText.textContent = PANEL_TEXT[status] || PANEL_TEXT.EXPIRED;
  show(els.expiredPanel);
  if (state.redirect && isValidHttpUrl(state.redirect)) {
    show(els.backBtn);
  }
}

/* ---------------- 二维码 ---------------- */

function renderQr() {
  if (!state.depositAddr) {
    return;
  }
  // 二维码内容：ethereum:{deposit_addr}?amount={expected_amount}
  var text = "ethereum:" + state.depositAddr + (state.amount !== "" ? "?amount=" + state.amount : "");
  if (typeof QRCode === "undefined" || !QRCode || typeof QRCode.toCanvas !== "function") {
    // 二维码库 CDN 加载失败：降级为仅展示地址文本
    hide(els.qrCanvas);
    return;
  }
  QRCode.toCanvas(els.qrCanvas, text, { width: QR_SIZE }, function (err) {
    if (err) {
      hide(els.qrCanvas);
      return;
    }
    show(els.qrCanvas);
  });
}

/* ---------------- 倒计时 ---------------- */

function startCountdown() {
  if (!state.expireAt || state.terminal) {
    return;
  }
  if (state.tickTimer !== null) {
    return; // 已在计时
  }
  updateCountdownText();
  state.tickTimer = setInterval(updateCountdownText, COUNTDOWN_TICK_MS);
}

function stopCountdown() {
  if (state.tickTimer !== null) {
    clearInterval(state.tickTimer);
    state.tickTimer = null;
  }
}

function updateCountdownText() {
  if (!state.expireAt) {
    stopCountdown();
    hide(els.countdown);
    return;
  }
  var remainMs = state.expireAt.getTime() - Date.now();
  if (remainMs <= 0) {
    els.countdownTime.textContent = "00:00";
    stopCountdown(); // 到 0 停止刷新，保持显示 00:00
    if (!state.terminal) {
      fetchPayment(); // 立即探一次，尽快拿到 EXPIRED
    }
    return;
  }
  var totalSec = Math.floor(remainMs / 1000);
  els.countdownTime.textContent = pad2(Math.floor(totalSec / 60)) + ":" + pad2(totalSec % 60);
}

/* ---------------- 复制 ---------------- */

function onCopyClick() {
  var addr = state.depositAddr;
  if (!addr) {
    toast("收款地址尚未生成");
    return;
  }
  if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
    navigator.clipboard.writeText(addr).then(function () {
      toast("已复制");
    }, copyFallback);
  } else {
    copyFallback();
  }
}

/* 非安全上下文（如 http://局域网IP）下 clipboard API 不可用时的降级方案 */
function copyFallback() {
  try {
    var ta = document.createElement("textarea");
    ta.value = state.depositAddr;
    ta.setAttribute("readonly", "readonly");
    ta.style.position = "fixed";
    ta.style.left = "-9999px";
    document.body.appendChild(ta);
    ta.select();
    var ok = document.execCommand("copy");
    document.body.removeChild(ta);
    toast(ok ? "已复制" : "复制失败，请手动复制");
  } catch (err) {
    toast("复制失败，请手动复制");
  }
}

/* ---------------- 返回商户 ---------------- */

/* 仅放行 http/https，防 javascript: 等协议注入 */
function isValidHttpUrl(raw) {
  try {
    var u = new URL(raw, window.location.href);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch (err) {
    return false;
  }
}

function onBackClick() {
  if (isValidHttpUrl(state.redirect)) {
    window.location.href = state.redirect;
  }
}

/* ---------------- toast（原生 div，无库） ---------------- */

function toast(msg) {
  els.toast.textContent = msg;
  show(els.toast);
  if (toastTimer !== null) {
    clearTimeout(toastTimer);
  }
  toastTimer = setTimeout(function () {
    hide(els.toast);
    toastTimer = null;
  }, TOAST_DURATION_MS);
}

/* ---------------- 启动 ---------------- */

function init() {
  cacheEls();
  bindEvents();

  // 解析 URL 参数：?pay_id=P...&redirect=<回跳商户地址>
  var search = new URLSearchParams(window.location.search);
  state.payId = (search.get("pay_id") || "").trim();
  state.redirect = (search.get("redirect") || "").trim();

  els.payId.textContent = state.payId || "--";

  if (!state.payId) {
    // 缺参：不轮询，仅提示
    els.errorTip.textContent = "缺少 pay_id 参数，请从商户页面重新发起支付";
    show(els.errorTip);
    return;
  }

  startPolling();
}

function bindEvents() {
  els.copyBtn.addEventListener("click", onCopyClick);
  els.backBtn.addEventListener("click", onBackClick);
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", init);
} else {
  init();
}
