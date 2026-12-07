import assert from "node:assert/strict";
import { beforeEach, describe, it } from "node:test";
import { mockResponse, setupDOM } from "../helpers/dom.js";

const win = setupDOM();
let observerCb = null;
globalThis.IntersectionObserver = class {
  constructor(cb) {
    observerCb = cb;
  }
  observe() {}
  disconnect() {}
};

let fetchRouter = async () => mockResponse(200, {});
globalThis.fetch = (url, opts) => fetchRouter(String(url), opts || {});

const reminders = await import("../../static/js/features/reminders.js");
const { runtime, setWaNumber, state } = await import("../../static/js/state.js");

reminders.initReminders();

describe("features/reminders.js", () => {
  beforeEach(() => {
    document.getElementById("toast-container").innerHTML = "";
    state.remindersData = [];
    state.totalReminders = 0;
    state.nextCursor = null;
    state.lastETag = null;
    runtime.targetNumbers = [];
    runtime.editTargetNumbers = [];
  });

  it("renders table, paginates, sorts, searches, toggles, edits, picks targets, and deletes", async () => {
    setWaNumber("628111");

    const remRow = {
      id: "rem-1",
      message: "*Check* server",
      target_wa: "628123",
      recurrence: "*/30 * * * *",
      scheduled_at: new Date(Date.now() + 3600_000).toISOString(),
      is_active: true,
      max_runs: 10,
      run_count: 2,
    };
    const remRow2 = {
      id: "rem-2",
      message: "Second job",
      target_wa: "",
      recurrence: "",
      scheduled_at: new Date(Date.now() - 3600_000).toISOString(),
      is_active: false,
      max_runs: 0,
      run_count: 1,
    };

    let pageCall = 0;
    fetchRouter = async (url, opts) => {
      if (url.includes("/toggle") && opts.method === "PATCH") {
        return mockResponse(200, { ...remRow, is_active: false });
      }
      if (url.endsWith("/rem-1") && opts.method === "PUT") {
        return mockResponse(200, { status: "updated" });
      }
      if (url.endsWith("/rem-1") && opts.method === "DELETE") {
        return mockResponse(204, "");
      }
      if (url === "/api/reminders" && opts.method === "DELETE") {
        return mockResponse(204, "");
      }
      if (url === "/api/wa/groups") {
        return mockResponse(200, [{ jid: "120363-1@g.us", name: "Dev Group" }]);
      }
      if (url === "/api/wa/contacts") {
        return mockResponse(200, [{ jid: "628999@s.whatsapp.net", name: "Budi" }]);
      }
      if (url.includes("cursor=c-next")) {
        return mockResponse(200, { data: [remRow2], total: 2, next_cursor: "" });
      }
      pageCall++;
      return mockResponse(200, { data: [remRow], total: 2, next_cursor: pageCall === 1 ? "c-next" : "" }, { ETag: '"e1"' });
    };

    await reminders.loadReminders(true);
    const list = document.getElementById("reminders-list");
    assert.equal(list.querySelectorAll("tr[data-id]").length, 1);

    observerCb?.([{ isIntersecting: true }]);
    await new Promise((r) => setTimeout(r, 20));
    assert.equal(list.querySelectorAll("tr[data-id]").length, 2);

    document.querySelector('th[data-sort="message"]').click();
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(state.sortBy, "message");

    const mobileSort = document.getElementById("mobile-sort");
    mobileSort.value = "target";
    mobileSort.dispatchEvent(new Event("change", { bubbles: true }));
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(state.sortBy, "target");

    document.getElementById("refresh-btn").click();
    const searchInput = document.getElementById("search-input");
    searchInput.value = "Check";
    searchInput.dispatchEvent(new Event("input"));
    await new Promise((r) => setTimeout(r, 330));

    const cb = list.querySelector('input[data-action="toggle"]');
    cb.checked = false;
    cb.dispatchEvent(new Event("change", { bubbles: true }));
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(state.remindersData[0].is_active, false);

    document.getElementById("pick-group-btn").click();
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(document.getElementById("picker-modal").classList.contains("active"), true);
    const modalSearch = document.getElementById("modal-search");
    modalSearch.value = "nomatch";
    modalSearch.dispatchEvent(new Event("input"));
    assert.ok(document.querySelector(".modal-list-empty"));
    modalSearch.value = "";
    modalSearch.dispatchEvent(new Event("input"));
    document.querySelector("#modal-list .pick-btn").click();
    assert.equal(runtime.targetNumbers.includes("120363-1@g.us"), true);

    document.getElementById("edit-pick-contact-btn").click();
    await new Promise((r) => setTimeout(r, 15));
    document.querySelector("#modal-list .pick-btn").click();
    assert.equal(runtime.editTargetNumbers.includes("628999@s.whatsapp.net"), true);

    list.querySelector('button[data-action="edit"]').click();
    assert.equal(document.getElementById("edit-modal").classList.contains("active"), true);
    document.getElementById("edit-recurrence").value = "bad";
    document.getElementById("edit-schedule-form").dispatchEvent(new Event("submit", { cancelable: true }));
    assert.ok(document.getElementById("em-recurrence-error").textContent);

    document.getElementById("edit-recurrence").value = "0 8 * * *";
    document.getElementById("edit-schedule-form").dispatchEvent(new Event("submit", { cancelable: true }));
    await new Promise((r) => setTimeout(r, 15));
    assert.equal(document.getElementById("edit-modal").classList.contains("active"), false);

    list.querySelector('button[data-action="delete"]').click();
    document.getElementById("confirm-delete-btn").click();
    await new Promise((r) => setTimeout(r, 15));
    document.getElementById("clear-all-btn").click();
    document.getElementById("confirm-delete-btn").click();
    await new Promise((r) => setTimeout(r, 15));
    void win;
  });
});
