import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "../helpers/dom.js";

setupDOM();

const { createEditor } = await import("../../static/js/ui/editor.js");

describe("ui/editor.js", () => {
  it("creates rich text editor and cleans empty markup on input", () => {
    const editor = createEditor("message-container-0");
    assert.ok(editor);

    const err = document.getElementById("sf-message-error");
    err.textContent = "Required";

    const boldBtn = document.querySelector(".lite-toolbar button");
    boldBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.equal(boldBtn.classList.contains("is-pressed"), true);
    boldBtn.dispatchEvent(new window.MouseEvent("mouseup"));
    assert.equal(boldBtn.classList.contains("is-pressed"), false);

    editor.innerHTML = "<br>";
    editor.dispatchEvent(new Event("input", { bubbles: true }));
    assert.equal(editor.innerHTML, "");
  });

  it("toggles monospace inline code on selection and collapsed caret, and clears it with removeFormat", () => {
    const editor = createEditor("message-container-0");
    assert.ok(editor);

    const monoBtn = document.querySelector('.lite-toolbar button[data-cmd="monospace"]');
    const clearBtn = document.querySelector('.lite-toolbar button[data-cmd="removeFormat"]');
    assert.ok(monoBtn);
    assert.ok(clearBtn);

    editor.textContent = "pg_dump";
    const textNode = editor.firstChild;
    const range = document.createRange();
    range.setStart(textNode, 0);
    range.setEnd(textNode, textNode.textContent.length);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);

    monoBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.equal(editor.querySelector("code.lite-code-inline")?.textContent, "pg_dump");

    const codeText = editor.querySelector("code.lite-code-inline").firstChild;
    const unwrapRange = document.createRange();
    unwrapRange.setStart(codeText, 0);
    unwrapRange.setEnd(codeText, codeText.textContent.length);
    sel.removeAllRanges();
    sel.addRange(unwrapRange);
    monoBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.equal(editor.querySelector("code"), null);
    assert.equal(editor.textContent, "pg_dump");

    editor.textContent = "ok";
    const collapsed = document.createRange();
    collapsed.setStart(editor.firstChild, 2);
    collapsed.collapse(true);
    sel.removeAllRanges();
    sel.addRange(collapsed);
    monoBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.ok(editor.querySelector("code.lite-code-inline"));
    monoBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.equal(editor.querySelector("code"), null);

    editor.innerHTML = '<code class="lite-code-inline">logs</code>';
    const logsText = editor.querySelector("code").firstChild;
    const clearRange = document.createRange();
    clearRange.setStart(logsText, 0);
    clearRange.setEnd(logsText, logsText.textContent.length);
    sel.removeAllRanges();
    sel.addRange(clearRange);
    clearBtn.dispatchEvent(new window.MouseEvent("mousedown", { bubbles: true }));
    assert.equal(editor.querySelector("code"), null);
    assert.equal(editor.textContent, "logs");
  });
});
