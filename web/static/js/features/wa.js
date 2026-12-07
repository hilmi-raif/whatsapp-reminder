import { waApi } from "../api.js";
import { t } from "../i18n.js";
import { EVENTS, setWaNumber, state } from "../state.js";
import { bindDialogDismiss, closeDialog, isDialogLocked, openDialog, setDialogBusy } from "../ui/modal.js";
import { showMsg } from "../ui/toast.js";
import { $, isValidPhonePairingFormat, log, setFieldError } from "../utils.js";

let activeQrStream = null;
let activePhoneStream = null;

function setPickerButtonsDisabled(disabled) {
  ["pick-group-btn", "pick-contact-btn", "edit-pick-group-btn", "edit-pick-contact-btn"].forEach((id) => {
    const btn = $(id);
    if (btn) btn.disabled = disabled;
  });
}

export function updateWaDash() {
  const waLinkActions = $("wa-link-actions");
  const qrContainer = $("qr-container");
  const codeContainer = $("code-container");
  const unlinkBtn = $("unlink-wa-btn");

  if (state.waNumber) {
    if (waLinkActions) waLinkActions.hidden = true;
    if (qrContainer) qrContainer.hidden = true;
    if (codeContainer) codeContainer.hidden = true;
    setPickerButtonsDisabled(false);
    if (unlinkBtn) {
      unlinkBtn.hidden = false;
      unlinkBtn.textContent = `${t("waDisconnect")} (${state.waNumber})`;
    }
  } else {
    if (waLinkActions) waLinkActions.hidden = false;
    setPickerButtonsDisabled(!state.dummyDirectory);
    if (unlinkBtn) {
      unlinkBtn.hidden = true;
      unlinkBtn.textContent = t("waDisconnect");
    }
  }
}

export async function loadWaStatus() {
  try {
    const res = await waApi.status();
    if (res.status === 401) {
      document.dispatchEvent(new CustomEvent(EVENTS.UNAUTHORIZED));
      return;
    }
    if (res.ok) {
      const data = await res.json();
      if (data.status === "connected") {
        setWaNumber(data.number);
        state.dummyDirectory = false;
      } else {
        setWaNumber(null);
        state.dummyDirectory = Boolean(data.dummy_directory);
      }
    }
  } catch (err) {
    log.error("wa", "failed to load status", err);
  }
  updateWaDash();
}

export function initWaConnection() {
  const qrBtn = $("link-wa-qr-btn");
  const phoneBtn = $("link-wa-phone-btn");
  const phoneInput = $("wa-phone");
  const phoneError = $("wa-phone-error");
  const qrContainer = $("qr-container");
  const qrLoading = $("qr-loading");
  const qrImg = $("qr-img");
  const codeContainer = $("code-container");
  const pairCodeDisplay = $("pair-code-display");
  const disconnectModal = $("disconnect-modal");
  const confirmDisconnectBtn = $("confirm-disconnect-btn");

  const closeStream = (stream) => {
    stream?.close();
    return null;
  };

  const handleLinkSuccess = (number, stream) => {
    setWaNumber(number);
    showMsg(`${t("waLinked")} ${number}`);
    stream.close();
    updateWaDash();
  };

  qrBtn?.addEventListener("click", () => {
    activePhoneStream = closeStream(activePhoneStream);
    if (phoneBtn) phoneBtn.disabled = false;
    if (qrContainer) qrContainer.hidden = false;
    if (codeContainer) codeContainer.hidden = true;
    if (qrLoading) qrLoading.hidden = false;
    if (qrImg) {
      qrImg.hidden = true;
      qrImg.removeAttribute("src");
    }
    qrBtn.disabled = true;

    activeQrStream = closeStream(activeQrStream);
    const stream = waApi.qrStream();
    activeQrStream = stream;

    stream.onmessage = (e) => {
      const data = JSON.parse(e.data);
      if (data.type === "qr") {
        if (data.image) {
          if (qrLoading) qrLoading.hidden = true;
          if (qrImg) {
            qrImg.hidden = false;
            qrImg.src = data.image;
          }
        } else {
          if (qrLoading) qrLoading.hidden = true;
          if (qrImg) qrImg.hidden = true;
          if (qrContainer) qrContainer.hidden = true;
          showMsg(t("qrUnavailable"), true);
        }
        qrBtn.disabled = false;
      } else if (data.type === "success") {
        handleLinkSuccess(data.number, stream);
      } else if (data.type === "error") {
        log.error("wa", "QR stream returned error", data.message);
        showMsg(data.message, true);
        stream.close();
        qrBtn.disabled = false;
        if (qrContainer) qrContainer.hidden = true;
      }
    };

    stream.onerror = (err) => {
      log.error("wa", "QR SSE connection lost", err);
      showMsg(t("waConnectionLost"), true);
      stream.close();
      qrBtn.disabled = false;
      if (qrContainer) qrContainer.hidden = true;
    };
  });

  phoneInput?.addEventListener("input", () => {
    phoneInput.setCustomValidity("");
    setFieldError(phoneError, "");
  });

  phoneBtn?.addEventListener("click", () => {
    setFieldError(phoneError, "");
    if (!phoneInput) return;
    phoneInput.setCustomValidity("");
    if (!phoneInput.reportValidity()) return;

    const phone = phoneInput.value.trim();
    if (!isValidPhonePairingFormat(phone)) {
      phoneInput.setCustomValidity(t("waInvalidPhone"));
      phoneInput.reportValidity();
      return;
    }

    activeQrStream = closeStream(activeQrStream);
    if (qrBtn) qrBtn.disabled = false;
    if (codeContainer) codeContainer.hidden = false;
    if (qrContainer) qrContainer.hidden = true;
    if (pairCodeDisplay) pairCodeDisplay.textContent = t("generatingCode");
    phoneBtn.disabled = true;

    activePhoneStream = closeStream(activePhoneStream);
    const stream = waApi.pairStream(phone);
    activePhoneStream = stream;

    stream.onmessage = (e) => {
      const data = JSON.parse(e.data);
      if (data.type === "code") {
        if (pairCodeDisplay) pairCodeDisplay.textContent = data.code;
        phoneBtn.disabled = false;
      } else if (data.type === "success") {
        handleLinkSuccess(data.number, stream);
      } else if (data.type === "error") {
        log.warn("wa", "pair stream returned error", data.message);
        setFieldError(phoneError, data.message);
        stream.close();
        phoneBtn.disabled = false;
        if (codeContainer) codeContainer.hidden = true;
      }
    };

    stream.onerror = (err) => {
      log.error("wa", "pair SSE connection lost", err);
      showMsg(t("waConnectionLost"), true);
      stream.close();
      phoneBtn.disabled = false;
      if (codeContainer) codeContainer.hidden = true;
    };
  });

  $("unlink-wa-btn")?.addEventListener("click", () => openDialog(disconnectModal));
  bindDialogDismiss(disconnectModal, [$("cancel-disconnect-btn")]);

  confirmDisconnectBtn?.addEventListener("click", async () => {
    if (isDialogLocked(disconnectModal)) return;
    setDialogBusy(disconnectModal, true);
    confirmDisconnectBtn.disabled = true;
    try {
      await waApi.unlink();
      setWaNumber(null);
      updateWaDash();
      showMsg(t("waUnlinked"));
    } catch (err) {
      log.error("wa", "failed to unlink session", err);
      showMsg(t("waUnlinkFailed"), true);
    } finally {
      setDialogBusy(disconnectModal, false);
      confirmDisconnectBtn.disabled = false;
      closeDialog(disconnectModal, true);
    }
  });

  document.addEventListener(EVENTS.LANG_CHANGE, () => {
    if (!$("app-view").hidden) updateWaDash();
  });
}
