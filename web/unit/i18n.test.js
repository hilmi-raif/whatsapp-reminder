import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "./helpers/dom.js";

setupDOM();

const i18n = await import("../static/js/i18n.js");
const { EVENTS } = await import("../static/js/state.js");

describe("i18n.js", () => {
  it("switches languages cleanly and updates DOM translations", () => {
    let eventLang = "";
    document.addEventListener(EVENTS.LANG_CHANGE, (e) => {
      eventLang = e.detail.lang;
    });

    i18n.applyLanguage("id");
    assert.equal(i18n.getLang(), "id");
    assert.equal(eventLang, "id");
    assert.equal(document.getElementById("lang-toggle").textContent, "EN");
    assert.equal(i18n.t("scheduleBtn"), "Jadwalkan");
    assert.equal(i18n.t("nonexistent_key"), "nonexistent_key");

    i18n.applyLanguage("en");
    assert.equal(i18n.getLang(), "en");
    assert.equal(document.getElementById("lang-toggle").textContent, "ID");
    assert.equal(i18n.t("scheduleBtn"), "Schedule");
  });
});
