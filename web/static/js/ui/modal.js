function syncBodyScroll() {
  document.body.style.overflow = document.querySelector(".modal-overlay.active") ? "hidden" : "";
}

export function isDialogLocked(modalEl) {
  return modalEl?.dataset.busy === "true";
}

export function openDialog(modalEl) {
  if (!modalEl) return;
  modalEl.classList.add("active");
  syncBodyScroll();
}

export function closeDialog(modalEl, force = false) {
  if (!modalEl || (!force && isDialogLocked(modalEl))) return;
  modalEl.classList.remove("active", "is-preloading");
  delete modalEl.dataset.busy;
  syncBodyScroll();
}

export function setDialogBusy(modalEl, busy) {
  if (!modalEl) return;
  if (busy) modalEl.dataset.busy = "true";
  else delete modalEl.dataset.busy;

  modalEl
    .querySelectorAll(".modal-close-btn, [data-modal-cancel]")
    .forEach((btn) => {
      btn.disabled = busy;
    });
}

export function setDialogPreloading(modalEl, loading) {
  const box = modalEl?.querySelector(".modal-box");
  if (!box) return;

  let spinner = box.querySelector(":scope > .modal-spinner");
  if (!spinner) {
    spinner = document.createElement("div");
    spinner.className = "modal-spinner";
    spinner.setAttribute("role", "status");
    spinner.setAttribute("aria-label", "Loading");
    spinner.innerHTML = '<span class="spinner-ring" aria-hidden="true"></span>';
    box.appendChild(spinner);
  }

  if (loading) {
    setDialogBusy(modalEl, true);
    modalEl.classList.add("is-preloading");
    openDialog(modalEl);
  } else {
    modalEl.classList.remove("is-preloading");
    setDialogBusy(modalEl, false);
  }
}

export function bindDialogDismiss(modalEl, closeBtns = [], onClose = null) {
  if (!modalEl) return;

  const tryClose = () => {
    if (isDialogLocked(modalEl)) return;
    closeDialog(modalEl);
    onClose?.();
  };

  modalEl.addEventListener("click", (e) => {
    if (e.target === modalEl) tryClose();
  });

  closeBtns.forEach((btn) => btn?.addEventListener("click", tryClose));

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && modalEl.classList.contains("active")) {
      const activeModals = document.querySelectorAll(".modal-overlay.active");
      if (activeModals[activeModals.length - 1] === modalEl) tryClose();
    }
  });
}
