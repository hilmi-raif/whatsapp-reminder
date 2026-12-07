import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "../helpers/dom.js";

setupDOM();

const modal = await import("../../static/js/ui/modal.js");

describe("ui/modal.js", () => {
  it("handles open/close, busy locking, preloading spinner, and dismiss events", () => {
    const dlg = document.getElementById("delete-modal");
    const cancelBtn = document.getElementById("cancel-delete-btn");
    let closedCount = 0;

    modal.bindDialogDismiss(dlg, [cancelBtn], () => {
      closedCount++;
    });

    modal.openDialog(dlg);
    assert.equal(dlg.classList.contains("active"), true);
    assert.equal(document.body.style.overflow, "hidden");

    modal.setDialogBusy(dlg, true);
    assert.equal(modal.isDialogLocked(dlg), true);
    assert.equal(cancelBtn.disabled, true);
    modal.closeDialog(dlg);
    assert.equal(dlg.classList.contains("active"), true);

    modal.setDialogPreloading(dlg, true);
    assert.equal(dlg.classList.contains("is-preloading"), true);
    assert.ok(dlg.querySelector(".modal-spinner .spinner-ring"));

    modal.setDialogPreloading(dlg, false);
    assert.equal(dlg.classList.contains("is-preloading"), false);
    assert.equal(modal.isDialogLocked(dlg), false);

    dlg.dispatchEvent(new Event("click", { bubbles: true }));
    assert.equal(dlg.classList.contains("active"), false);
    assert.equal(closedCount, 1);

    modal.openDialog(dlg);
    document.dispatchEvent(new window.KeyboardEvent("keydown", { key: "Escape" }));
    assert.equal(dlg.classList.contains("active"), false);
    assert.equal(closedCount, 2);
  });
});
