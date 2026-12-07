import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "../helpers/dom.js";

setupDOM();

const { enhanceSelect } = await import("../../static/js/ui/select.js");

describe("ui/select.js", () => {
  it("enhances select, opens dropdown, and updates selected option", () => {
    const selectEl = document.getElementById("mobile-sort");
    let changedTo = "";
    selectEl.addEventListener("change", (e) => {
      changedTo = e.target.value;
    });

    enhanceSelect(selectEl);
    enhanceSelect(selectEl);

    const wrapper = selectEl.closest(".custom-select-wrapper");
    const control = wrapper.querySelector(".custom-select-control");
    const dropdown = wrapper.querySelector(".custom-select-dropdown");
    const options = wrapper.querySelectorAll(".custom-select-option");

    assert.equal(options.length, 4);
    assert.equal(control.textContent.trim(), "Scheduled For");

    control.click();
    assert.equal(dropdown.classList.contains("open"), true);
    assert.equal(control.getAttribute("aria-expanded"), "true");

    options[1].click();
    assert.equal(changedTo, "message");
    assert.equal(dropdown.classList.contains("open"), false);
    assert.equal(control.textContent.trim(), "Message");

    control.click();
    document.body.click();
    assert.equal(dropdown.classList.contains("open"), false);
  });
});
