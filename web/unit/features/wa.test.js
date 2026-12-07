import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";
import { mockResponse, setupDOM } from "../helpers/dom.js";

setupDOM();

class FakeEventSource {
  static instances = [];
  constructor(url) {
    this.url = url;
    this.closed = false;
    FakeEventSource.instances.push(this);
  }
  close() {
    this.closed = true;
  }
}
globalThis.EventSource = FakeEventSource;

let fetchRouter = async () => mockResponse(200, {});
globalThis.fetch = (url, opts) => fetchRouter(String(url), opts || {});

const auth = await import("../../static/js/features/auth.js");
const wa = await import("../../static/js/features/wa.js");
const { EVENTS, setWaNumber, state } = await import("../../static/js/state.js");

document.addEventListener(EVENTS.UNAUTHORIZED, auth.showLogin);
wa.initWaConnection();

describe("features/wa.js", () => {
  beforeEach(() => {
    document.getElementById("toast-container").innerHTML = "";
    FakeEventSource.instances = [];
    setWaNumber(null);
    state.dummyDirectory = false;
  });

  it("handles status loading, QR stream, phone pairing, and unlink modal", async () => {
    fetchRouter = async () => mockResponse(401, {});
    await wa.loadWaStatus();
    assert.equal(document.getElementById("login-view").hidden, false);

    fetchRouter = async () => mockResponse(200, { status: "not_linked", dummy_directory: true });
    await wa.loadWaStatus();
    assert.equal(document.getElementById("unlink-wa-btn").hidden, true);
    assert.equal(document.getElementById("wa-link-actions").hidden, false);

    document.getElementById("link-wa-qr-btn").click();
    const qrStream = FakeEventSource.instances.at(-1);
    qrStream.onmessage({ data: JSON.stringify({ type: "qr", image: "data:image/png;base64,AAA" }) });
    assert.equal(document.getElementById("qr-img").hidden, false);
    qrStream.onmessage({ data: JSON.stringify({ type: "qr" }) });
    assert.equal(document.getElementById("qr-container").hidden, true);
    qrStream.onmessage({ data: JSON.stringify({ type: "error", message: "expired" }) });
    qrStream.onerror();

    const phoneInput = document.getElementById("wa-phone");
    phoneInput.value = "123";
    phoneInput.dispatchEvent(new Event("input"));
    document.getElementById("link-wa-phone-btn").click();

    phoneInput.value = "+628123456789";
    document.getElementById("link-wa-phone-btn").click();
    const pairStream = FakeEventSource.instances.at(-1);
    pairStream.onmessage({ data: JSON.stringify({ type: "code", code: "1234-ABCD" }) });
    assert.equal(document.getElementById("pair-code-display").textContent, "1234-ABCD");
    pairStream.onmessage({ data: JSON.stringify({ type: "error", message: "pair err" }) });
    pairStream.onerror();
    pairStream.onmessage({ data: JSON.stringify({ type: "success", number: "628123456789" }) });
    assert.equal(state.waNumber, "628123456789");
    assert.equal(document.getElementById("unlink-wa-btn").hidden, false);
    assert.match(document.getElementById("unlink-wa-btn").textContent, /628123456789/);

    fetchRouter = async (url, opts) => {
      if (url === "/api/wa" && opts.method === "DELETE") return mockResponse(204, "");
      return mockResponse(200, {});
    };
    document.getElementById("unlink-wa-btn").click();
    document.getElementById("confirm-disconnect-btn").click();
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(state.waNumber, null);
  });
});
