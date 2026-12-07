import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";
import { mockResponse, setupDOM } from "../helpers/dom.js";

setupDOM();

const auth = await import("../../static/js/features/auth.js");

let fetchRouter = async () => mockResponse(200, {});
globalThis.fetch = (url, opts) => fetchRouter(String(url), opts || {});

auth.initThemeAndLang();
auth.initAuth({ onAuthenticated: async () => {} });

describe("features/auth.js", () => {
  beforeEach(() => {
    document.getElementById("toast-container").innerHTML = "";
  });

  it("handles session boot, theme/lang toggles, password toggle, login states, and logout", async () => {
    fetchRouter = async () => mockResponse(401, { error: "Unauthorized" });
    await auth.bootApp({ onAuthenticated: async () => {} });
    assert.equal(document.getElementById("login-view").hidden, false);
    assert.equal(document.getElementById("app-container").classList.contains("is-ready"), true);

    fetchRouter = async () => mockResponse(200, { status: "ok", version: "0.1.0" });
    await auth.bootApp({ onAuthenticated: async () => {} });
    assert.equal(document.getElementById("app-version").textContent, "v0.1.0");

    fetchRouter = async () => mockResponse(200, { status: "ok", version: "v1.9.9-test" });
    await auth.bootApp({ onAuthenticated: async () => {} });
    assert.equal(document.getElementById("app-version").textContent, "v1.9.9-test");
    assert.equal(document.getElementById("app-view").hidden, false);

    document.getElementById("theme-toggle").click();
    assert.equal(document.documentElement.getAttribute("data-theme"), "dark");
    document.getElementById("lang-toggle").click();
    assert.equal(document.documentElement.lang, "id");
    document.getElementById("lang-toggle").click();
    assert.equal(document.documentElement.lang, "en");

    fetchRouter = async () => mockResponse(204, "");
    document.getElementById("logout-btn").click();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(document.getElementById("login-view").hidden, false);

    const pwd = document.getElementById("login-password");
    document.getElementById("toggle-password").click();
    assert.equal(pwd.type, "text");
    document.getElementById("toggle-password").click();
    assert.equal(pwd.type, "password");

    document.getElementById("login-username").value = "admin";
    pwd.value = "wrong";

    fetchRouter = async () => mockResponse(401, { error: "Invalid" });
    document.getElementById("login-form").dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 10));

    for (const retrySec of [15, 120, 65]) {
      fetchRouter = async () => mockResponse(429, { retry_after_seconds: retrySec }, { "Content-Type": "application/json" });
      document.getElementById("login-form").dispatchEvent(new Event("submit", { cancelable: true }));
      await new Promise((r) => setTimeout(r, 10));
    }
    assert.match(document.getElementById("toast-container").textContent, /1 minute\(s\) 5 second\(s\)/);

    fetchRouter = async () => {
      throw new Error("offline");
    };
    document.getElementById("login-form").dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 10));

    fetchRouter = async () => mockResponse(200, { status: "ok" });
    document.getElementById("login-form").dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(document.getElementById("app-view").hidden, false);
  });
});
