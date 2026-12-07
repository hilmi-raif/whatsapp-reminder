import { t } from "../i18n.js";
import { runtime } from "../state.js";
import { isValidWaFormat, setFieldError } from "../utils.js";

export function createTargetChips({ listKey, containerEl, inputEl, addBtnEl, errorEl }) {
  const render = () => {
    if (!containerEl) return;
    containerEl.innerHTML = "";
    const list = runtime[listKey] || [];
    list.forEach((jid, idx) => {
      const chip = document.createElement("span");
      chip.className = "chip";
      const label = runtime.groupsCache[jid] || runtime.contactsCache[jid] || jid;
      const text = document.createTextNode(label);
      const removeBtn = document.createElement("button");
      removeBtn.type = "button";
      removeBtn.className = "chip-remove-btn";
      removeBtn.innerHTML = "&times;";
      removeBtn.addEventListener("click", () => {
        runtime[listKey].splice(idx, 1);
        render();
        setFieldError(errorEl, "");
      });
      chip.append(text, removeBtn);
      containerEl.appendChild(chip);
    });
  };

  const addCurrent = () => {
    if (!inputEl) return;
    setFieldError(errorEl, "");
    inputEl.setCustomValidity("");
    const val = inputEl.value.trim();

    if (!val || !isValidWaFormat(val)) {
      inputEl.setCustomValidity(t("targetFormatError"));
      inputEl.reportValidity();
      return;
    }
    if (runtime[listKey].includes(val)) {
      inputEl.setCustomValidity(t("alreadyAdded"));
      inputEl.reportValidity();
      return;
    }

    runtime[listKey].push(val);
    render();
    inputEl.value = "";
    inputEl.focus();
  };

  addBtnEl?.addEventListener("click", addCurrent);
  inputEl?.addEventListener("keydown", (e) => {
    if (e.key === "Enter") {
      e.preventDefault();
      addCurrent();
    }
  });
  inputEl?.addEventListener("input", () => {
    inputEl.setCustomValidity("");
    setFieldError(errorEl, "");
  });

  return { render };
}
