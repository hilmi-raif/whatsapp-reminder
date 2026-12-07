import { authApi } from "../api.js";
import { applyLanguage, getLang, t } from "../i18n.js";
import { STORAGE_KEYS } from "../state.js";
import { showMsg } from "../ui/toast.js";
import { $, log } from "../utils.js";

function parsePositiveInt(value) {
  const parsed = Number.parseInt(value, 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : 0;
}

async function getRetryAfterSeconds(res) {
  let seconds = parsePositiveInt(res.headers.get("Retry-After"));
  try {
    if ((res.headers.get("Content-Type") || "").includes("application/json")) {
      const data = await res.json();
      seconds = Math.max(seconds, parsePositiveInt(data?.retry_after_seconds));
    }
  } catch (err) {
    log.warn("auth", "failed to parse retry-after payload", err);
  }
  return seconds;
}

function rateLimitMessage(seconds) {
  if (!seconds) return t("loginRateLimitedUnknown");
  const min = Math.floor(seconds / 60);
  const sec = seconds % 60;
  if (min === 0) return `${t("loginRateLimited")} ${sec} ${t("timeSeconds")}.`;
  if (sec === 0) return `${t("loginRateLimited")} ${min} ${t("timeMinutes")}.`;
  return `${t("loginRateLimited")} ${min} ${t("timeMinutes")} ${sec} ${t("timeSeconds")}.`;
}

export function showLogin() {
  $("login-view").hidden = false;
  $("app-view").hidden = true;
  $("logout-btn").hidden = true;
}

export async function showApp(onReady) {
  $("login-view").hidden = true;
  $("app-view").hidden = false;
  $("logout-btn").hidden = false;
  await onReady?.();
}

export function initThemeAndLang() {
  const themeToggle = $("theme-toggle");
  const syncThemeText = (theme) => {
    if (themeToggle) themeToggle.textContent = theme === "dark" ? t("lightMode") : t("darkMode");
  };

  syncThemeText(document.documentElement.getAttribute("data-theme") || "light");
  themeToggle?.addEventListener("click", () => {
    const next = document.documentElement.getAttribute("data-theme") === "light" ? "dark" : "light";
    document.documentElement.setAttribute("data-theme", next);
    localStorage.setItem(STORAGE_KEYS.THEME, next);
    syncThemeText(next);
  });

  const langToggle = $("lang-toggle");
  if (langToggle) {
    langToggle.textContent = getLang() === "en" ? "ID" : "EN";
    langToggle.addEventListener("click", () => {
      applyLanguage(getLang() === "en" ? "id" : "en");
    });
  }
}

export function initAuth({ onAuthenticated }) {
  const loginForm = $("login-form");
  const logoutBtn = $("logout-btn");

  $("toggle-password")?.addEventListener("click", function () {
    const pwd = $("login-password");
    const isHidden = pwd.type === "password";
    pwd.type = isHidden ? "text" : "password";
    $("eye-open").toggleAttribute("hidden", isHidden);
    $("eye-closed").toggleAttribute("hidden", !isHidden);
    this.title = isHidden ? t("hidePassword") : t("showPassword");
  });

  loginForm?.addEventListener("submit", async (e) => {
    e.preventDefault();
    try {
      const res = await authApi.login({
        username: $("login-username").value,
        password: $("login-password").value,
        rememberMe: $("login-remember").checked,
      });

      if (res.ok) {
        showMsg(t("loginSuccess"));
        await showApp(onAuthenticated);
      } else if (res.status === 429) {
        showMsg(rateLimitMessage(await getRetryAfterSeconds(res)), true, 5000);
      } else {
        showMsg(t("loginFailed"), true);
      }
    } catch (err) {
      log.error("auth", "login request failed", err);
      showMsg(t("loginError"), true);
    }
  });

  logoutBtn?.addEventListener("click", async () => {
    loginForm?.reset();
    try {
      await authApi.logout();
    } catch (err) {
      log.warn("auth", "logout request failed", err);
    }
    showMsg(t("logoutSuccess"));
    showLogin();
  });
}

function formatVersion(version) {
  const value = String(version || "").trim();
  if (!value) return "";
  return /^v/i.test(value) ? value : `v${value}`;
}

export async function bootApp({ onAuthenticated }) {
  applyLanguage(getLang());
  try {
    const res = await authApi.session();
    if (res.ok) {
      const data = await res.json().catch(() => ({}));
      const verEl = $("app-version");
      const versionText = formatVersion(data?.version);
      if (verEl && versionText) {
        verEl.textContent = versionText;
        verEl.title = versionText;
      }
      await showApp(onAuthenticated);
    } else {
      showLogin();
    }
  } catch (err) {
    log.error("auth", "session boot failed", err);
    showLogin();
  } finally {
    const container = $("app-container");
    if (container) {
      container.style.opacity = "1";
      container.classList.add("is-ready");
    }
  }
}
