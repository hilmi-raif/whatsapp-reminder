import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "./helpers/dom.js";

setupDOM();

const { STORAGE_KEYS, setWaNumber, state } = await import("../static/js/state.js");

describe("state.js", () => {
  it("persists and clears linked WhatsApp number consistently", () => {
    setWaNumber("628111222333");
    assert.equal(state.waNumber, "628111222333");
    assert.equal(localStorage.getItem(STORAGE_KEYS.WA_NUMBER), "628111222333");

    setWaNumber(null);
    assert.equal(state.waNumber, null);
    assert.equal(localStorage.getItem(STORAGE_KEYS.WA_NUMBER), null);
  });
});
