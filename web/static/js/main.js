import { bootApp, initAuth, initThemeAndLang, showLogin } from "./features/auth.js";
import { initReminders, loadReminders } from "./features/reminders.js";
import { initScheduleForm } from "./features/schedule.js";
import { initWaConnection, loadWaStatus } from "./features/wa.js";
import { EVENTS } from "./state.js";

document.addEventListener("DOMContentLoaded", () => {
  const loadDashboard = () => Promise.all([loadWaStatus(), loadReminders(true)]);

  initThemeAndLang();
  initWaConnection();
  initScheduleForm({ onCreated: () => loadReminders(true) });
  initReminders();
  initAuth({ onAuthenticated: loadDashboard });

  document.addEventListener(EVENTS.UNAUTHORIZED, showLogin);
  bootApp({ onAuthenticated: loadDashboard });
});
