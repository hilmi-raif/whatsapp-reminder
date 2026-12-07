import { remindersApi, waApi } from "../api.js";
import { t } from "../i18n.js";
import { EVENTS, runtime, state } from "../state.js";
import { createTargetChips } from "../ui/chips.js";
import { createEditor } from "../ui/editor.js";
import {
  bindDialogDismiss,
  closeDialog,
  isDialogLocked,
  openDialog,
  setDialogBusy,
  setDialogPreloading,
} from "../ui/modal.js";
import { enhanceSelect } from "../ui/select.js";
import { showMsg } from "../ui/toast.js";
import {
  $,
  applyFieldError,
  clearErrors,
  escapeHtml,
  formatHumanDate,
  formatWhatsAppMarkdown,
  log,
  setFieldError,
  validateReminderFields,
} from "../utils.js";

const BATCH_SIZE = 20;
let isLoadingMore = false;

function setTableOpacity(val) {
  const list = $("reminders-list");
  const empty = $("reminders-empty");
  if (list) list.style.opacity = val;
  if (empty) empty.style.opacity = val;
}

function buildRowCellsHTML(rem) {
  const recurrence = (rem.recurrence || "").trim();
  const isRecurring = recurrence !== "";
  const isExpired = !isRecurring && new Date(rem.scheduled_at) < new Date();
  const scheduledDisplay = rem.is_active ? formatHumanDate(rem.scheduled_at) : "-";
  const runs = rem.run_count || 0;

  let recurrenceDisplay = "-";
  if (isRecurring) {
    recurrenceDisplay = rem.max_runs > 0 ? `${recurrence} (${runs}/${rem.max_runs})` : `${recurrence} (${runs}x)`;
  } else if (rem.max_runs > 0) {
    recurrenceDisplay = `(${runs}/${rem.max_runs})`;
  } else if (runs > 0) {
    recurrenceDisplay = `${runs}x`;
  }

  return `
    <td data-label="${t("thMessage")}"><div class="cell-scroll-text">${formatWhatsAppMarkdown(rem.message)}</div></td>
    <td data-label="${t("thTarget")}"><div class="cell-scroll-text">${escapeHtml(rem.target_wa ? rem.target_wa.split(",").join(", ") : t("yourself"))}</div></td>
    <td data-label="${t("thNextTime")}"><div class="cell-meta-text">${escapeHtml(scheduledDisplay)}</div></td>
    <td data-label="${t("thRecurrence")}"><div class="cell-meta-text">${escapeHtml(recurrenceDisplay)}</div></td>
    <td data-label="${t("thStatus")}" align="center">
      <input type="checkbox" data-action="toggle" ${rem.is_active ? "checked" : ""} ${isExpired ? "disabled" : ""}>
    </td>
    <td data-label="${t("thActions")}">
      <div class="action-buttons">
        <button type="button" data-action="edit">${t("edit")}</button>
        <button type="button" data-action="delete" class="btn-danger">${t("delete")}</button>
      </div>
    </td>`;
}

function renderTable(reminders) {
  const list = $("reminders-list");
  const empty = $("reminders-empty");
  if (!list) return;

  const table = list.closest("table");
  const isEmpty = reminders.length === 0;
  table?.classList.toggle("table-empty", isEmpty);

  if (isEmpty) {
    list.innerHTML = "";
    if (empty) {
      empty.textContent = t("noReminders");
      empty.hidden = false;
    }
    state.remindersData = [];
    return;
  }

  if (empty) empty.hidden = true;

  const existingRows = Object.fromEntries(
    Array.from(list.querySelectorAll("tr[data-id]")).map((row) => [row.dataset.id, row]),
  );

  const fragment = document.createDocumentFragment();
  for (const rem of reminders) {
    const html = buildRowCellsHTML(rem);
    let row = existingRows[rem.id];
    if (row) {
      if (row.innerHTML.trim() !== html.trim()) row.innerHTML = html;
    } else {
      row = document.createElement("tr");
      row.dataset.id = rem.id;
      row.innerHTML = html;
    }
    fragment.appendChild(row);
  }

  list.innerHTML = "";
  list.appendChild(fragment);
  state.remindersData = reminders;
}

function updateSortIndicators() {
  ["message", "target", "time", "recurrence"].forEach((col) => {
    const span = $(`sort-${col}`);
    if (!span) return;
    span.textContent = state.sortBy === col ? (state.sortOrder === "asc" ? " \u2191" : " \u2193") : "";
  });
  const mobileSort = $("mobile-sort");
  if (mobileSort) mobileSort.value = state.sortBy || "time";
}

function updateSentinel() {
  const sentinel = $("reminders-scroll-sentinel");
  if (sentinel) sentinel.hidden = !state.nextCursor;
}

export async function loadReminders(fresh = true) {
  runtime.activeController?.abort();
  runtime.activeController = new AbortController();

  try {
    if (fresh) {
      state.nextCursor = null;
      setTableOpacity("0.5");
    }

    const fetchLimit = fresh ? state.pageSize : Math.max(state.pageSize, state.remindersData.length);
    const res = await remindersApi.list(
      { limit: fetchLimit, search: state.searchTerm, sortBy: state.sortBy, sortOrder: state.sortOrder },
      runtime.activeController.signal,
      state.lastETag,
    );

    if (res.status === 304 || !res.ok) return;

    const json = await res.json();
    const etag = res.headers.get("ETag");
    if (etag) state.lastETag = etag;

    state.totalReminders = json.total ?? 0;
    state.nextCursor = json.next_cursor ?? null;

    renderTable(json.data || []);
    updateSentinel();
    updateSortIndicators();
  } catch (err) {
    if (err.name !== "AbortError") log.error("reminders", "failed to load list", err);
  } finally {
    setTableOpacity("1");
  }
}

async function loadMoreReminders() {
  if (isLoadingMore || !state.nextCursor) return;
  isLoadingMore = true;

  try {
    const res = await remindersApi.list({
      limit: state.pageSize,
      cursor: state.nextCursor,
      search: state.searchTerm,
      sortBy: state.sortBy,
      sortOrder: state.sortOrder,
    });
    if (!res.ok) return;

    const json = await res.json();
    const incoming = json.data || [];
    state.totalReminders = json.total ?? state.totalReminders;
    state.nextCursor = json.next_cursor ?? null;

    const seen = new Set(state.remindersData.map((r) => r.id));
    renderTable([...state.remindersData, ...incoming.filter((r) => !seen.has(r.id))]);
    updateSentinel();
  } catch (err) {
    log.error("reminders", "failed to load next page", err);
  } finally {
    isLoadingMore = false;
    updateSentinel();
  }
}

function initPickerModal() {
  const modal = $("picker-modal");
  const titleEl = $("modal-title");
  const searchEl = $("modal-search");
  const listEl = $("modal-list");

  let allItems = [];
  let filtered = [];
  let rendered = 0;
  let targetScope = "schedule";

  const appendBatch = () => {
    const slice = filtered.slice(rendered, rendered + BATCH_SIZE);
    slice.forEach((item) => {
      const row = document.createElement("div");
      row.className = "modal-list-item";
      row.innerHTML = `
        <div class="modal-list-meta">
          <strong>${escapeHtml(item.label)}</strong>
          <small>${escapeHtml(item.jid)}</small>
        </div>
        <button type="button" class="pick-btn">${t("pick")}</button>
      `;

      const pick = () => {
        const listKey = targetScope === "edit" ? "editTargetNumbers" : "targetNumbers";
        if (runtime[listKey].includes(item.jid)) {
          showMsg(t("alreadyAdded"), true);
          return;
        }
        runtime[listKey].push(item.jid);
        document.dispatchEvent(new CustomEvent(EVENTS.TARGETS_UPDATED, { detail: { target: targetScope } }));
        closeDialog(modal);
      };

      row.querySelector(".pick-btn").addEventListener("click", (e) => {
        e.stopPropagation();
        pick();
      });
      row.addEventListener("click", pick);
      listEl.appendChild(row);
    });
    rendered += slice.length;
  };

  const renderList = (query) => {
    listEl.innerHTML = "";
    listEl.scrollTop = 0;
    const q = query.toLowerCase();
    filtered = allItems.filter((item) => item.label.toLowerCase().includes(q));
    rendered = 0;

    if (filtered.length === 0) {
      const empty = document.createElement("div");
      empty.className = "modal-list-empty";
      empty.textContent = t("noContactsFound");
      listEl.appendChild(empty);
      return;
    }
    appendBatch();
  };

  const openPicker = async (kind, scope, btn) => {
    const isGroups = kind === "groups";
    if (btn) btn.disabled = true;
    setDialogPreloading(modal, true);
    try {
      const list = await (isGroups ? waApi.groups() : waApi.contacts());
      if (!Array.isArray(list) || list.length === 0) {
        setDialogPreloading(modal, false);
        closeDialog(modal, true);
        showMsg(t(isGroups ? "noGroupsFound" : "noContactsFound"), true);
        return;
      }

      const cache = isGroups ? runtime.groupsCache : runtime.contactsCache;
      allItems = list.map((item) => {
        cache[item.jid] = item.name;
        return { jid: item.jid, label: isGroups ? item.name : `${item.name} (${item.jid})` };
      });
      targetScope = scope;
      titleEl.textContent = t(isGroups ? "pickGroup" : "pickContact");
      searchEl.value = "";
      renderList("");
      setDialogPreloading(modal, false);
      openDialog(modal);
      searchEl.focus();
    } catch (err) {
      log.error("reminders", `failed to load ${kind}`, err);
      setDialogPreloading(modal, false);
      closeDialog(modal, true);
      showMsg(t(isGroups ? "loadGroupsFailed" : "loadContactsFailed"), true);
    } finally {
      if (btn) btn.disabled = false;
    }
  };

  searchEl?.addEventListener("input", (e) => renderList(e.target.value));
  listEl?.addEventListener("scroll", () => {
    if (rendered < filtered.length && listEl.scrollTop + listEl.clientHeight >= listEl.scrollHeight - 40) {
      appendBatch();
    }
  });
  bindDialogDismiss(modal, [$("modal-close-btn")]);

  [
    ["pick-group-btn", "groups", "schedule"],
    ["pick-contact-btn", "contacts", "schedule"],
    ["edit-pick-group-btn", "groups", "edit"],
    ["edit-pick-contact-btn", "contacts", "edit"],
  ].forEach(([id, kind, scope]) => {
    const btn = $(id);
    btn?.addEventListener("click", () => openPicker(kind, scope, btn));
  });
}

function initEditModal() {
  runtime.editEditor = createEditor("edit-message-container");

  const modal = $("edit-modal");
  const form = $("edit-schedule-form");
  const recInput = $("edit-recurrence");
  const maxRunsInput = $("edit-max-runs");
  const targetInput = $("edit-target-input");
  const errMap = {
    message: $("em-message-error"),
    target_wa: $("em-target-error"),
    recurrence: $("em-recurrence-error"),
    max_runs: $("em-max-runs-error"),
  };

  const chips = createTargetChips({
    listKey: "editTargetNumbers",
    containerEl: $("edit-target-chips"),
    inputEl: targetInput,
    addBtnEl: $("edit-add-target-btn"),
    errorEl: errMap.target_wa,
  });

  document.addEventListener(EVENTS.TARGETS_UPDATED, (e) => {
    if (e.detail?.target === "edit") chips.render();
  });

  recInput?.addEventListener("input", () => setFieldError(errMap.recurrence, ""));
  maxRunsInput?.addEventListener("input", () => setFieldError(errMap.max_runs, ""));
  bindDialogDismiss(modal, [$("close-edit-btn")]);

  form?.addEventListener("submit", async (e) => {
    e.preventDefault();
    clearErrors(form);

    const id = $("edit-id").value;
    const payload = validateReminderFields({
      editorEl: runtime.editEditor,
      recEl: recInput,
      maxRunsEl: maxRunsInput,
      targetEl: targetInput,
      errMap,
    });
    if (!payload || isDialogLocked(modal)) return;

    const btn = $("edit-save-btn");
    const originalText = btn?.textContent;
    setDialogBusy(modal, true);
    if (btn) {
      btn.disabled = true;
      btn.textContent = t("editLoading");
    }

    try {
      await remindersApi.update(id, {
        ...payload,
        target_wa: runtime.editTargetNumbers.join(","),
      });
      closeDialog(modal, true);
      showMsg(t("editSuccess"));
      state.lastETag = null;
      await loadReminders(false);
    } catch (err) {
      log.error("reminders", "failed to update reminder", err);
      applyFieldError(err, errMap, (reason) => showMsg(reason || t("editNetError"), true));
    } finally {
      setDialogBusy(modal, false);
      if (btn) {
        btn.disabled = false;
        btn.textContent = originalText || t("saveChanges");
      }
    }
  });

  return (id) => {
    clearErrors(form);
    const rem = state.remindersData.find((r) => r.id === id);
    if (!rem) {
      showMsg(t("editNotFound"), true);
      return;
    }
    $("edit-id").value = rem.id;
    if (runtime.editEditor) runtime.editEditor.innerHTML = formatWhatsAppMarkdown(rem.message);
    runtime.editTargetNumbers = rem.target_wa
      ? rem.target_wa.split(",").map((s) => s.trim()).filter(Boolean)
      : [];
    chips.render();
    if (targetInput) targetInput.value = "";
    if (recInput) recInput.value = (rem.recurrence || "").trim();
    if (maxRunsInput) maxRunsInput.value = rem.max_runs || 0;
    openDialog(modal);
  };
}

function initDeleteModal() {
  const modal = $("delete-modal");
  const titleEl = $("delete-modal-title");
  const msgEl = $("delete-modal-message");
  const confirmBtn = $("confirm-delete-btn");

  const openConfirm = (mode, id = null) => {
    runtime.deleteMode = mode;
    runtime.deleteId = id;
    titleEl.textContent = t(mode === "all" ? "deleteAll" : "deleteTitle");
    msgEl.textContent = t(mode === "all" ? "deleteAllMessage" : "deleteMessage");
    openDialog(modal);
  };

  $("clear-all-btn")?.addEventListener("click", () => openConfirm("all"));
  bindDialogDismiss(modal, [$("cancel-delete-btn")], () => {
    runtime.deleteId = null;
  });

  confirmBtn?.addEventListener("click", async () => {
    if (isDialogLocked(modal)) return;
    setDialogBusy(modal, true);
    confirmBtn.disabled = true;
    confirmBtn.textContent = t("deleting");

    try {
      if (runtime.deleteMode === "single" && runtime.deleteId) {
        await remindersApi.remove(runtime.deleteId);
        $("reminders-list")?.querySelector(`tr[data-id="${runtime.deleteId}"]`)?.remove();
        showMsg(t("deleted"));
        state.lastETag = null;
        await loadReminders(false);
      } else {
        await remindersApi.removeAll();
        showMsg(t("allDeleted"));
        state.lastETag = null;
        await loadReminders(true);
      }
      closeDialog(modal, true);
    } catch (err) {
      log.error("reminders", "failed to delete", err);
      showMsg(t("deleteFailed"), true);
    } finally {
      setDialogBusy(modal, false);
      confirmBtn.disabled = false;
      confirmBtn.textContent = t("confirmDelete");
      runtime.deleteId = null;
    }
  });

  return (id) => openConfirm("single", id);
}

export function initReminders() {
  initPickerModal();
  const openEdit = initEditModal();
  const openDelete = initDeleteModal();

  const list = $("reminders-list");
  const table = list?.closest("table");
  const mobileSort = $("mobile-sort");
  const searchInput = $("search-input");
  const sentinel = $("reminders-scroll-sentinel");

  enhanceSelect(mobileSort);

  table?.querySelector("thead")?.addEventListener("click", (e) => {
    const col = e.target.closest("th[data-sort]")?.dataset.sort;
    if (!col || state.totalReminders === 0) return;
    state.sortOrder = state.sortBy === col && state.sortOrder === "asc" ? "desc" : "asc";
    state.sortBy = col;
    state.lastETag = null;
    loadReminders(true);
  });

  mobileSort?.addEventListener("change", (e) => {
    state.sortBy = e.target.value;
    state.sortOrder = "asc";
    state.lastETag = null;
    loadReminders(true);
  });

  let searchTimer;
  searchInput?.addEventListener("input", (e) => {
    clearTimeout(searchTimer);
    state.searchTerm = e.target.value.trim();
    searchTimer = setTimeout(() => {
      state.lastETag = null;
      loadReminders(true);
    }, 300);
  });

  $("refresh-btn")?.addEventListener("click", () => {
    state.lastETag = null;
    loadReminders(false);
    showMsg(t("dataRefreshed"));
  });

  list?.addEventListener("change", async (e) => {
    if (e.target.dataset.action !== "toggle") return;
    const row = e.target.closest("tr[data-id]");
    const id = row?.dataset.id;
    if (!id) return;

    e.target.disabled = true;
    try {
      const rem = await remindersApi.toggle(id);
      const idx = state.remindersData.findIndex((r) => r.id === id);
      if (idx !== -1) state.remindersData[idx] = rem;
      const timeCell = row.children[2]?.querySelector(".cell-meta-text");
      if (timeCell) timeCell.textContent = rem.is_active ? formatHumanDate(rem.scheduled_at) : "-";
      e.target.checked = Boolean(rem.is_active);
      showMsg(rem.is_active ? t("statusActive") : t("statusInactive"));
    } catch (err) {
      log.error("reminders", "failed to toggle status", err);
      showMsg(t("toggleFailed"), true);
      state.lastETag = null;
      loadReminders(false);
    } finally {
      e.target.disabled = false;
    }
  });

  list?.addEventListener("click", (e) => {
    const btn = e.target.closest("button[data-action]");
    const id = btn?.closest("tr[data-id]")?.dataset.id;
    if (!id) return;
    if (btn.dataset.action === "edit") openEdit(id);
    if (btn.dataset.action === "delete") openDelete(id);
  });

  if (sentinel && "IntersectionObserver" in window) {
    const wrapper = list?.closest(".table-wrapper");
    const root = window.innerWidth >= 1024 && wrapper ? wrapper : null;
    new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) loadMoreReminders();
      },
      { root, rootMargin: "100px" },
    ).observe(sentinel);
  }

  document.addEventListener(EVENTS.LANG_CHANGE, () => {
    if (!$("app-view").hidden) {
      renderTable(state.remindersData);
      updateSentinel();
      updateSortIndicators();
    }
  });
}
