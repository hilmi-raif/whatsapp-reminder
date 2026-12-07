async function requestJson(url, options = {}, fallbackError = "Request failed") {
  const res = await fetch(url, options);
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: fallbackError }));
    const err = new Error(body.error || fallbackError);
    err.details = body.details;
    err.status = res.status;
    throw err;
  }
  if (res.status === 204) return null;
  const text = await res.text();
  return text ? JSON.parse(text) : null;
}

export const authApi = {
  session: () => fetch("/api/session"),
  login: (payload) =>
    fetch("/api/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }),
  logout: () => fetch("/api/logout", { method: "POST" }),
};

export const waApi = {
  status: () => fetch("/api/wa/status"),
  groups: () => requestJson("/api/wa/groups", {}, "Failed to load groups"),
  contacts: () => requestJson("/api/wa/contacts", {}, "Failed to load contacts"),
  unlink: () => requestJson("/api/wa", { method: "DELETE" }, "Failed to disconnect"),
  qrStream: () => new EventSource("/api/wa/qr"),
  pairStream: (phone) => new EventSource(`/api/wa/pair?phone=${encodeURIComponent(phone)}`),
};

export const remindersApi = {
  list({ limit = 20, cursor, search, sortBy, sortOrder }, signal, etag) {
    const params = new URLSearchParams({ limit: String(limit) });
    if (cursor) params.set("cursor", cursor);
    if (search) params.set("search", search);
    if (sortBy) {
      params.set("sortBy", sortBy);
      params.set("order", sortOrder || "asc");
    }
    const headers = etag ? { "If-None-Match": etag } : {};
    return fetch(`/api/reminders?${params}`, { signal, headers });
  },
  create: (payload) =>
    requestJson(
      "/api/reminders",
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      },
      "Failed to create reminder",
    ),
  update: (id, payload) =>
    requestJson(
      `/api/reminders/${id}`,
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      },
      "Failed to update reminder",
    ),
  remove: (id) =>
    requestJson(`/api/reminders/${id}`, { method: "DELETE" }, "Failed to delete reminder"),
  removeAll: () =>
    requestJson("/api/reminders", { method: "DELETE" }, "Failed to delete all reminders"),
  toggle: (id) =>
    requestJson(`/api/reminders/${id}/toggle`, { method: "PATCH" }, "Failed to toggle reminder"),
};
