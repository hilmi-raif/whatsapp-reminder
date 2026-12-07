import { t } from "../i18n.js";

export function enhanceSelect(selectEl) {
  if (!selectEl || selectEl.dataset.enhanced === "true") return;
  selectEl.dataset.enhanced = "true";

  const wrapper = document.createElement("div");
  wrapper.className = "custom-select-wrapper";

  const control = document.createElement("button");
  control.type = "button";
  control.className = "custom-select-control";
  control.setAttribute("aria-haspopup", "listbox");
  control.setAttribute("aria-expanded", "false");

  const valueLabel = document.createElement("span");
  valueLabel.className = "custom-select-value";

  const arrow = document.createElement("span");
  arrow.className = "custom-select-arrow";
  arrow.setAttribute("aria-hidden", "true");

  control.append(valueLabel, arrow);

  const dropdown = document.createElement("div");
  dropdown.className = "custom-select-dropdown";
  dropdown.setAttribute("role", "listbox");

  const formatLabel = (opt) => {
    const prefixKey = selectEl.dataset.prefixI18n;
    const prefix = prefixKey ? t(prefixKey) : "";
    if (!opt) return prefix;
    if (opt.value === "") return prefix || opt.textContent;
    return prefix ? `${prefix} ${opt.textContent}` : opt.textContent;
  };

  const syncFromSelect = () => {
    const selectedIndex = selectEl.selectedIndex >= 0 ? selectEl.selectedIndex : 0;
    valueLabel.textContent = formatLabel(selectEl.options[selectedIndex]);
    dropdown.innerHTML = "";

    Array.from(selectEl.options).forEach((opt, idx) => {
      if (opt.value === "") return;
      const item = document.createElement("div");
      const selected = idx === selectedIndex;
      item.className = `custom-select-option${selected ? " selected" : ""}`;
      item.setAttribute("role", "option");
      item.setAttribute("aria-selected", selected ? "true" : "false");
      item.textContent = formatLabel(opt);
      item.addEventListener("click", (e) => {
        e.stopPropagation();
        if (selectEl.selectedIndex !== idx) {
          selectEl.selectedIndex = idx;
          selectEl.dispatchEvent(new Event("change", { bubbles: true }));
        }
        dropdown.classList.remove("open");
        control.setAttribute("aria-expanded", "false");
        syncFromSelect();
      });
      dropdown.appendChild(item);
    });
  };

  control.addEventListener("click", (e) => {
    e.stopPropagation();
    const willOpen = !dropdown.classList.contains("open");
    document.querySelectorAll(".custom-select-dropdown.open").forEach((el) => el.classList.remove("open"));
    if (willOpen) syncFromSelect();
    dropdown.classList.toggle("open", willOpen);
    control.setAttribute("aria-expanded", willOpen ? "true" : "false");
  });

  document.addEventListener("click", (e) => {
    if (!wrapper.contains(e.target)) {
      dropdown.classList.remove("open");
      control.setAttribute("aria-expanded", "false");
    }
  });

  new MutationObserver(syncFromSelect).observe(selectEl, {
    childList: true,
    subtree: true,
    characterData: true,
  });
  selectEl.addEventListener("change", syncFromSelect);

  selectEl.style.display = "none";
  selectEl.parentNode.insertBefore(wrapper, selectEl);
  wrapper.append(selectEl, control, dropdown);
  syncFromSelect();
}
