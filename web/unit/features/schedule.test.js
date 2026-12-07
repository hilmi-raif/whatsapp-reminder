import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";
import { mockResponse, setupDOM } from "../helpers/dom.js";

setupDOM();

let fetchRouter = async () => mockResponse(200, {});
globalThis.fetch = (url, opts) => fetchRouter(String(url), opts || {});

let createdCount = 0;
const schedule = await import("../../static/js/features/schedule.js");
const { runtime, setWaNumber } = await import("../../static/js/state.js");

schedule.initScheduleForm({
  onCreated: async () => {
    createdCount++;
  },
});

describe("features/schedule.js", () => {
  beforeEach(() => {
    document.getElementById("toast-container").innerHTML = "";
    createdCount = 0;
    runtime.targetNumbers = [];
  });

  it("validates fields, surfaces server field errors, creates reminders, and resets form", async () => {
    const form = document.getElementById("schedule-form");
    setWaNumber(null);
    form.dispatchEvent(new Event("submit", { cancelable: true }));
    assert.match(document.getElementById("toast-container").textContent, /Connect WhatsApp first/);

    setWaNumber("628111");
    runtime.scheduleEditor.innerHTML = "";
    document.getElementById("recurrence").value = "bad-cron";
    document.getElementById("target-wa-input").value = "628999";
    form.dispatchEvent(new Event("submit", { cancelable: true }));
    assert.ok(document.getElementById("sf-message-error").textContent);

    document.getElementById("target-wa-input").value = "";
    runtime.targetNumbers = ["628222"];
    runtime.scheduleEditor.innerHTML = "Standup time";
    document.getElementById("recurrence").value = "0 9 * * *";
    document.getElementById("max-runs").value = "5";

    fetchRouter = async () => mockResponse(400, { error: "Bad cron", details: { field: "recurrence" } });
    form.dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 10));
    assert.equal(document.getElementById("sf-recurrence-error").textContent, "Bad cron");

    fetchRouter = async (url, opts) => {
      if (url === "/api/reminders" && opts.method === "POST") return mockResponse(201, { id: "new-1" });
      return mockResponse(200, {});
    };
    form.dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(createdCount, 1);
    assert.equal(runtime.scheduleEditor.innerHTML, "");
    assert.equal(document.getElementById("recurrence").value, "0 9 * * *");
    assert.deepEqual(runtime.targetNumbers, ["628222"]);

    document.getElementById("reset-schedule-btn").click();
    assert.equal(document.getElementById("reset-modal").classList.contains("active"), true);
    assert.deepEqual(runtime.targetNumbers, ["628222"]);

    document.getElementById("cancel-reset-btn").click();
    assert.equal(document.getElementById("reset-modal").classList.contains("active"), false);
    assert.deepEqual(runtime.targetNumbers, ["628222"]);

    document.getElementById("reset-schedule-btn").click();
    document.getElementById("confirm-reset-btn").click();
    assert.equal(document.getElementById("reset-modal").classList.contains("active"), false);
    assert.deepEqual(runtime.targetNumbers, []);
  });
});
