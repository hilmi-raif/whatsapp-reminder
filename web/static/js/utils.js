import { getLang, t } from "./i18n.js";

export const $ = (id) => document.getElementById(id);

export const log = {
  warn: (scope, message, detail) =>
    console.warn(`[${scope}] ${message}`, ...(detail === undefined ? [] : [detail])),
  error: (scope, message, detail) =>
    console.error(`[${scope}] ${message}`, ...(detail === undefined ? [] : [detail])),
};

export function setFieldError(el, msg = "") {
  if (el) el.textContent = msg;
}

export function clearErrors(scope = document) {
  scope.querySelectorAll(".field-error").forEach((el) => {
    el.textContent = "";
  });
}

export function escapeHtml(str) {
  const div = document.createElement("div");
  div.textContent = str ?? "";
  return div.innerHTML;
}

export function formatWhatsAppMarkdown(text) {
  if (!text) return "";
  return escapeHtml(text)
    .replace(/\*(.+?)\*/gs, "<b>$1</b>")
    .replace(/_(.+?)_/gs, "<i>$1</i>")
    .replace(/~(.+?)~/gs, "<s>$1</s>")
    .replace(/```(.+?)```/gs, '<code class="lite-code-inline">$1</code>');
}

export function htmlToWAMarkdown(html) {
  const text = (html || "")
    .replace(/\u200B/g, "")
    .replace(/<(strong|b)>(.*?)<\/\1>/gi, "*$2*")
    .replace(/<(em|i)>(.*?)<\/\1>/gi, "_$2_")
    .replace(/<(s|strike)>(.*?)<\/\1>/gi, "~$2~")
    .replace(/<pre[^>]*>([\s\S]*?)<\/pre>/gi, "```\n$1\n```\n")
    .replace(/<code[^>]*>([\s\S]*?)<\/code>/gi, (_, inner) => (inner ? `\`\`\`${inner}\`\`\`` : ""))
    .replace(/<span[^>]*class="[^"]*\blite-code-inline\b[^"]*"[^>]*>([\s\S]*?)<\/span>/gi, (_, inner) =>
      inner ? `\`\`\`${inner}\`\`\`` : "",
    )
    .replace(/<p><br><\/p>/g, "\n")
    .replace(/<\/p><p>/g, "\n")
    .replace(/<br>/g, "\n")
    .replace(/<[^>]+>/g, "");

  const txt = document.createElement("textarea");
  txt.innerHTML = text;
  return txt.value.trim();
}

export function formatHumanDate(isoString) {
  const date = new Date(isoString);
  if (!isoString || Number.isNaN(date.getTime())) return "-";

  const now = new Date();
  const dDate = new Date(date.getFullYear(), date.getMonth(), date.getDate());
  const dNow = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const diffDays = Math.round((dDate - dNow) / (1000 * 60 * 60 * 24));
  const lang = getLang();
  const locale = `${lang}-${lang.toUpperCase()}`;
  const timeStr = date.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });

  if (diffDays === 0) return `${t("todayAt")} ${timeStr}`;
  if (diffDays === 1) return `${t("tomorrowAt")} ${timeStr}`;
  if (diffDays === -1) return `${t("yesterdayAt")} ${timeStr}`;

  return date.toLocaleString(locale, {
    weekday: "short",
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function isValidWaFormat(val) {
  if (!val) return false;
  return (
    /^\d{6,15}$/.test(val) ||
    /^\d+-\d+(@g\.us)?$/.test(val) ||
    /^\d+@(s\.whatsapp\.net|g\.us|broadcast)$/.test(val)
  );
}

export function isValidCron(val) {
  if (!val) return false;
  const parts = val.trim().split(/\s+/);
  return parts.length === 5 && parts.every((part) => /^[0-9*,/\-]+$/.test(part));
}

export function isValidPhonePairingFormat(val) {
  if (!val) return false;
  const digits = val.replace(/\D/g, "");
  return digits.length >= 8 && digits.length <= 20;
}

export function validateReminderFields({ editorEl, recEl, maxRunsEl, targetEl, errMap }) {
  const message = htmlToWAMarkdown(editorEl?.innerHTML || "");
  const recurrence = recEl?.value.trim() || "";
  const maxRuns = maxRunsEl ? Number.parseInt(maxRunsEl.value, 10) || 0 : 0;

  let hasError = false;
  if (!message) {
    setFieldError(errMap.message, t("messageEmpty"));
    hasError = true;
  } else if (message.length > 4000) {
    setFieldError(errMap.message, t("messageTooLong"));
    hasError = true;
  }
  if (!isValidCron(recurrence)) {
    setFieldError(errMap.recurrence, t("invalidCronFormat"));
    hasError = true;
  }
  if (targetEl?.value.trim()) {
    setFieldError(errMap.target_wa, t("targetNotAdded"));
    hasError = true;
  }
  return hasError ? null : { message, recurrence, max_runs: maxRuns };
}

export function applyFieldError(err, errMap, onFallback) {
  const reason = err?.message || String(err);
  const field = err?.details?.field;
  if (field && errMap[field]) {
    setFieldError(errMap[field], reason);
  } else {
    onFallback(reason);
  }
}
