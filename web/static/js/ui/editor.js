import { t } from "../i18n.js";
import { $ } from "../utils.js";

const COMMANDS = [
  { cmd: "bold", label: "<b>B</b>", title: "Bold" },
  { cmd: "italic", label: "<i>I</i>", title: "Italic" },
  { cmd: "strikeThrough", label: "<s>S</s>", title: "Strikethrough" },
  { cmd: "monospace", label: '<span class="lite-toolbar-mono">&lt;/&gt;</span>', title: "Monospace" },
  { cmd: "removeFormat", label: "T\u0338", title: "Clear formatting" },
];

function findAncestorCode(node, root) {
  let cur = node;
  while (cur && cur !== root) {
    if (cur.nodeType === 1 && cur.tagName === "CODE") return cur;
    cur = cur.parentNode;
  }
  return null;
}

function unwrapCodeElement(codeEl) {
  const parent = codeEl?.parentNode;
  if (!parent) return;
  const frag = document.createDocumentFragment();
  while (codeEl.firstChild) {
    const child = codeEl.firstChild;
    if (child.nodeType === 3 && child.textContent === "\u200B") {
      codeEl.removeChild(child);
    } else {
      frag.appendChild(child);
    }
  }
  parent.replaceChild(frag, codeEl);
  parent.normalize();
}

function getEditorSelection(content) {
  const sel = window.getSelection();
  if (!sel || sel.rangeCount === 0) return null;
  const range = sel.getRangeAt(0);
  if (!content.contains(range.commonAncestorContainer)) return null;
  return { sel, range };
}

function toggleMonospace(content) {
  content.focus();
  const active = getEditorSelection(content);
  if (!active) return;
  const { sel, range } = active;

  const startCode = findAncestorCode(range.startContainer, content);
  const endCode = findAncestorCode(range.endContainer, content);
  if (startCode && startCode === endCode) {
    if (range.collapsed) {
      if (startCode.textContent === "\u200B") {
        startCode.remove();
        return;
      }
      const exitRange = document.createRange();
      exitRange.setStartAfter(startCode);
      exitRange.collapse(true);
      sel.removeAllRanges();
      sel.addRange(exitRange);
      return;
    }
    unwrapCodeElement(startCode);
    return;
  }

  const codeEl = document.createElement("code");
  codeEl.className = "lite-code-inline";

  if (range.collapsed) {
    const marker = document.createTextNode("\u200B");
    codeEl.appendChild(marker);
    range.insertNode(codeEl);
    const caret = document.createRange();
    caret.setStart(marker, 1);
    caret.collapse(true);
    sel.removeAllRanges();
    sel.addRange(caret);
    return;
  }

  const extracted = range.extractContents();
  extracted.querySelectorAll("code").forEach((nested) => unwrapCodeElement(nested));
  codeEl.appendChild(extracted);
  range.insertNode(codeEl);

  const selected = document.createRange();
  selected.selectNodeContents(codeEl);
  sel.removeAllRanges();
  sel.addRange(selected);
}

function clearFormatting(content) {
  document.execCommand("removeFormat", false, null);
  const active = getEditorSelection(content);
  if (!active) return;
  const { range } = active;

  const toUnwrap = new Set();
  const startCode = findAncestorCode(range.startContainer, content);
  const endCode = findAncestorCode(range.endContainer, content);
  if (startCode) toUnwrap.add(startCode);
  if (endCode) toUnwrap.add(endCode);
  if (!range.collapsed) {
    content.querySelectorAll("code").forEach((codeEl) => {
      if (typeof range.intersectsNode === "function" && range.intersectsNode(codeEl)) {
        toUnwrap.add(codeEl);
      }
    });
  }
  toUnwrap.forEach((codeEl) => unwrapCodeElement(codeEl));
}

export function createEditor(containerId) {
  const container = $(containerId);
  if (!container) return null;
  container.innerHTML = "";

  const wrapper = document.createElement("div");
  wrapper.className = "lite-editor";

  const content = document.createElement("div");
  content.className = "lite-content";
  content.contentEditable = "true";
  content.setAttribute("data-placeholder", t("typeMessagePlaceholder"));

  const toolbar = document.createElement("div");
  toolbar.className = "lite-toolbar";
  COMMANDS.forEach(({ cmd, label, title }) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "lite-toolbar-btn";
    btn.dataset.cmd = cmd;
    btn.innerHTML = label;
    btn.title = title;
    btn.setAttribute("aria-label", title);
    btn.addEventListener("mousedown", (e) => {
      e.preventDefault();
      btn.classList.add("is-pressed");
      if (cmd === "monospace") {
        toggleMonospace(content);
      } else if (cmd === "removeFormat") {
        clearFormatting(content);
      } else {
        document.execCommand(cmd, false, null);
      }
    });
    btn.addEventListener("mouseup", () => btn.classList.remove("is-pressed"));
    btn.addEventListener("mouseleave", () => btn.classList.remove("is-pressed"));
    toolbar.appendChild(btn);
  });

  content.addEventListener("input", () => {
    if (content.innerHTML === "<br>" || content.innerHTML === "<div><br></div>" || content.innerText.trim() === "") {
      content.innerHTML = "";
    }
    const scope = content.closest(".message-block, .form-section");
    const errEl = scope?.querySelector(".field-error");
    if (errEl) errEl.textContent = "";
  });

  wrapper.append(toolbar, content);
  container.appendChild(wrapper);
  return content;
}
