import { remindersApi } from "../api.js";
import { t } from "../i18n.js";
import { EVENTS, runtime, state } from "../state.js";
import { createTargetChips } from "../ui/chips.js";
import { createEditor } from "../ui/editor.js";
import { bindDialogDismiss, closeDialog, openDialog } from "../ui/modal.js";
import { showMsg } from "../ui/toast.js";
import {
  $,
  applyFieldError,
  clearErrors,
  log,
  setFieldError,
  validateReminderFields,
} from "../utils.js";

export function initScheduleForm({ onCreated }) {
  runtime.scheduleEditor = createEditor("message-container-0");

  const form = $("schedule-form");
  const cronInput = $("recurrence");
  const maxRunsInput = $("max-runs");
  const targetInput = $("target-wa-input");

  const errMap = {
    message: $("sf-message-error"),
    target_wa: $("sf-target-error"),
    recurrence: $("sf-recurrence-error"),
    max_runs: $("sf-max-runs-error"),
  };

  const chips = createTargetChips({
    listKey: "targetNumbers",
    containerEl: $("target-chips"),
    inputEl: targetInput,
    addBtnEl: $("add-target-btn"),
    errorEl: errMap.target_wa,
  });

  document.addEventListener(EVENTS.TARGETS_UPDATED, (e) => {
    if (e.detail?.target === "schedule") chips.render();
  });

  cronInput?.addEventListener("input", () => setFieldError(errMap.recurrence, ""));
  maxRunsInput?.addEventListener("input", () => setFieldError(errMap.max_runs, ""));

  const resetModal = $("reset-modal");
  bindDialogDismiss(resetModal, [$("cancel-reset-btn")]);

  $("reset-schedule-btn")?.addEventListener("click", () => {
    openDialog(resetModal);
  });

  $("confirm-reset-btn")?.addEventListener("click", () => {
    form?.reset();
    if (runtime.scheduleEditor) runtime.scheduleEditor.innerHTML = "";
    runtime.targetNumbers = [];
    chips.render();
    clearErrors(form);
    closeDialog(resetModal, true);
  });

  form?.addEventListener("submit", async (e) => {
    e.preventDefault();
    clearErrors(form);

    if (!state.waNumber) {
      showMsg(t("waNotLinked"), true);
      return;
    }

    const payload = validateReminderFields({
      editorEl: runtime.scheduleEditor,
      recEl: cronInput,
      maxRunsEl: maxRunsInput,
      targetEl: targetInput,
      errMap,
    });
    if (!payload) return;

    const btn = $("schedule-btn");
    const originalText = btn?.textContent;
    if (btn) {
      btn.disabled = true;
      btn.textContent = "...";
    }

    try {
      await remindersApi.create({
        ...payload,
        target_wa: runtime.targetNumbers.join(","),
      });

      showMsg(`1 ${t("scheduled")}`);
      if (runtime.scheduleEditor) {
        runtime.scheduleEditor.innerHTML = "";
        runtime.scheduleEditor.focus();
      }
      state.lastETag = null;
      await onCreated?.();
    } catch (err) {
      log.error("schedule", "failed to create reminder", err);
      applyFieldError(err, errMap, (reason) => showMsg(reason, true, 8000));
    } finally {
      if (btn) {
        btn.disabled = false;
        btn.textContent = originalText || t("scheduleBtn");
      }
    }
  });
}
