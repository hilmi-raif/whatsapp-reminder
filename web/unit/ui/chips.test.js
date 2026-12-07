import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "../helpers/dom.js";

setupDOM();

const { createTargetChips } = await import("../../static/js/ui/chips.js");
const { runtime } = await import("../../static/js/state.js");

describe("ui/chips.js", () => {
  it("adds, deduplicates, validates, and removes target chips", () => {
    runtime.targetNumbers = [];
    runtime.groupsCache["120363-1@g.us"] = "Team Group";
    const inputEl = document.getElementById("target-wa-input");
    const addBtnEl = document.getElementById("add-target-btn");
    const containerEl = document.getElementById("target-chips");
    const errorEl = document.getElementById("sf-target-error");

    const chips = createTargetChips({
      listKey: "targetNumbers",
      containerEl,
      inputEl,
      addBtnEl,
      errorEl,
    });

    inputEl.value = "not-valid";
    addBtnEl.click();
    assert.equal(runtime.targetNumbers.length, 0);

    inputEl.value = "120363-1@g.us";
    inputEl.dispatchEvent(new window.KeyboardEvent("keydown", { key: "Enter" }));
    assert.deepEqual(runtime.targetNumbers, ["120363-1@g.us"]);
    assert.match(containerEl.textContent, /Team Group/);

    inputEl.value = "120363-1@g.us";
    addBtnEl.click();
    assert.equal(runtime.targetNumbers.length, 1);

    inputEl.value = "";
    inputEl.dispatchEvent(new Event("input"));
    containerEl.querySelector("button").click();
    assert.equal(runtime.targetNumbers.length, 0);
    chips.render();
  });
});
