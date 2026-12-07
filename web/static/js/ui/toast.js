import { t } from "../i18n.js";
import { $, escapeHtml } from "../utils.js";

const toastTimers = new WeakMap();

function dismissToast(toast) {
  if (toast.dataset.dismissing === "true") return;
  const timer = toastTimers.get(toast);
  if (timer) {
    clearTimeout(timer);
    toastTimers.delete(toast);
  }
  toast.dataset.dismissing = "true";
  toast.style.animation = "toast-out 0.2s ease-in forwards";
  setTimeout(() => toast.remove(), 200);
}

function scheduleDismiss(toast, durationMs) {
  const prevTimer = toastTimers.get(toast);
  if (prevTimer) clearTimeout(prevTimer);

  if (durationMs > 0) {
    const timer = setTimeout(() => {
      if (toast.isConnected) dismissToast(toast);
    }, Math.max(1000, durationMs));
    toastTimers.set(toast, timer);
  } else {
    toastTimers.delete(toast);
  }
}

export function showMsg(message, isError = false, durationMs = 3000) {
  const container = $("toast-container");
  if (!container) return null;

  const key = `${isError ? "error" : "success"}:${String(message)}`;
  const latestActiveToast = Array.from(container.children).find(
    (el) => el.dataset.dismissing !== "true",
  );
  if (latestActiveToast?.dataset.toastKey === key) {
    scheduleDismiss(latestActiveToast, durationMs);
    return latestActiveToast;
  }

  const toast = document.createElement("div");
  toast.className = `toast ${isError ? "error" : "success"}`;
  toast.dataset.toastKey = key;
  toast.innerHTML = `
    <span>${escapeHtml(message)}</span>
    <button class="toast-close" type="button" title="${t("toastClose")}">&times;</button>
  `;

  toast.querySelector(".toast-close").addEventListener("click", () => dismissToast(toast));
  container.prepend(toast);
  scheduleDismiss(toast, durationMs);
  return toast;
}
