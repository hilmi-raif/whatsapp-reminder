export const STORAGE_KEYS = {
  WA_NUMBER: "rm_wa_number",
  THEME: "rm_theme",
  LANG: "rm_lang",
};

export const EVENTS = {
  UNAUTHORIZED: "app:unauthorized",
  LANG_CHANGE: "app:langchange",
  TARGETS_UPDATED: "app:targets-updated",
};

export const state = {
  waNumber: localStorage.getItem(STORAGE_KEYS.WA_NUMBER) || null,
  dummyDirectory: false,
  pageSize: 20,
  sortBy: "time",
  sortOrder: "asc",
  searchTerm: "",
  totalReminders: 0,
  nextCursor: null,
  lastETag: null,
  remindersData: [],
};

export const runtime = {
  activeController: null,
  targetNumbers: [],
  editTargetNumbers: [],
  groupsCache: {},
  contactsCache: {},
  scheduleEditor: null,
  editEditor: null,
  deleteId: null,
  deleteMode: "single",
};

export function setWaNumber(number) {
  state.waNumber = number || null;
  if (state.waNumber) {
    localStorage.setItem(STORAGE_KEYS.WA_NUMBER, state.waNumber);
  } else {
    localStorage.removeItem(STORAGE_KEYS.WA_NUMBER);
  }
}
