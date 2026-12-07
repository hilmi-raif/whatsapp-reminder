import fs from "node:fs";
import path from "node:path";
import { Window } from "happy-dom";

const htmlPath = path.resolve("web/static/index.html");
const rawHtml = fs.readFileSync(htmlPath, "utf8");

export function setupDOM() {
  const win = new Window({ url: "http://127.0.0.1:18090/" });
  win.document.open();
  win.document.write(rawHtml.replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, ""));
  win.document.close();
  win.document.documentElement.setAttribute("data-theme", "light");

  globalThis.window = win;
  globalThis.document = win.document;
  globalThis.localStorage = win.localStorage;
  globalThis.Event = win.Event;
  globalThis.CustomEvent = win.CustomEvent;
  globalThis.HTMLElement = win.HTMLElement;
  globalThis.MutationObserver = win.MutationObserver;
  globalThis.IntersectionObserver = class {
    constructor(cb) {
      this.cb = cb;
    }
    observe() {}
    disconnect() {}
  };
  win.document.execCommand = () => true;

  for (const el of win.document.querySelectorAll("input, select, textarea, button")) {
    if (typeof el.reportValidity !== "function") {
      el.reportValidity = () => !el._customValidity;
    }
    if (typeof el.setCustomValidity !== "function") {
      el.setCustomValidity = (msg) => {
        el._customValidity = msg || "";
      };
    }
  }
  return win;
}

export function mockResponse(status, body, headers = {}) {
  const map = new Map(
    Object.entries(headers).map(([k, v]) => [k.toLowerCase(), String(v)]),
  );
  const rawText = typeof body === "string" ? body : JSON.stringify(body ?? "");
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (k) => map.get(k.toLowerCase()) ?? null,
    },
    json: async () => (typeof body === "string" ? JSON.parse(body) : body),
    text: async () => rawText,
  };
}
