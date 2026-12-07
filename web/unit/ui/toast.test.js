import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "../helpers/dom.js";

setupDOM();

const { showMsg } = await import("../../static/js/ui/toast.js");

describe("ui/toast.js", () => {
  it("prepends toasts, supports error variant, and dismisses cleanly", () => {
    const container = document.getElementById("toast-container");
    container.innerHTML = "";

    showMsg("First", false, 0);
    showMsg("Second", true, 0);

    assert.equal(container.children.length, 2);
    assert.match(container.children[0].textContent, /Second/);
    assert.equal(container.children[0].classList.contains("error"), true);
    assert.equal(container.children[1].classList.contains("success"), true);

    const closeBtn = container.children[0].querySelector(".toast-close");
    closeBtn.click();
    closeBtn.click();
    assert.equal(container.children[0].dataset.dismissing, "true");
  });

  it("deduplicates consecutive identical toasts and allows re-showing after a different toast or dismiss", () => {
    const container = document.getElementById("toast-container");
    container.innerHTML = "";

    const first = showMsg("Deleted", false, 0);
    const dup = showMsg("Deleted", false, 0);
    assert.equal(first, dup);
    assert.equal(container.children.length, 1);

    showMsg("Data refreshed", false, 0);
    const repeatedAfterDifferent = showMsg("Deleted", false, 0);
    assert.notEqual(repeatedAfterDifferent, first);
    assert.equal(container.children.length, 3);

    showMsg("Deleted", true, 0);
    assert.equal(container.children.length, 4);

    container.firstElementChild.querySelector(".toast-close").click();
    const afterDismiss = showMsg("Deleted", true, 0);
    assert.equal(container.children.length, 5);
    assert.equal(afterDismiss.classList.contains("error"), true);
  });
});
