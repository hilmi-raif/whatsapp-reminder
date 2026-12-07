import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { setupDOM } from "./helpers/dom.js";

setupDOM();

const i18n = await import("../static/js/i18n.js");
const utils = await import("../static/js/utils.js");

describe("utils.js", () => {
  it("validates WhatsApp targets, cron strings, and pairing phone numbers", () => {
    assert.equal(utils.isValidWaFormat("628123456789"), true);
    assert.equal(utils.isValidWaFormat("12036301-12345@g.us"), true);
    assert.equal(utils.isValidWaFormat("628123@s.whatsapp.net"), true);
    assert.equal(utils.isValidWaFormat("abc"), false);
    assert.equal(utils.isValidWaFormat(""), false);

    assert.equal(utils.isValidCron("*/30 * * * *"), true);
    assert.equal(utils.isValidCron("0 8 * * 1-5"), true);
    assert.equal(utils.isValidCron("* * *"), false);
    assert.equal(utils.isValidCron(""), false);

    assert.equal(utils.isValidPhonePairingFormat("+62 812-3456-7890"), true);
    assert.equal(utils.isValidPhonePairingFormat("12345"), false);
    assert.equal(utils.isValidPhonePairingFormat(""), false);
  });

  it("converts HTML to WA markdown and formats WA markdown safely", () => {
    const md = utils.htmlToWAMarkdown(
      '<p><b>Bold</b> <i>Italic</i> <s>Strike</s> <code>inline</code> <span class="lite-code-inline">legacy</span> <code>\u200B</code></p><pre>block</pre><p><br></p><p>Next</p>',
    );
    assert.match(md, /\*Bold\* _Italic_ ~Strike~ ```inline``` ```legacy```/);
    assert.doesNotMatch(md, /``````/);
    assert.match(md, /```\nblock\n```/);

    const formatted = utils.formatWhatsAppMarkdown("<script>*hi*</script> _there_ ~old~ ```code```");
    assert.doesNotMatch(formatted, /<script>/);
    assert.match(formatted, /<b>hi<\/b>/);
    assert.match(formatted, /<i>there<\/i>/);
    assert.match(formatted, /<s>old<\/s>/);
    assert.match(formatted, /<code class="lite-code-inline">code<\/code>/);
    assert.equal(utils.htmlToWAMarkdown(formatted), "<script>*hi*</script> _there_ ~old~ ```code```");
    assert.equal(utils.formatWhatsAppMarkdown(""), "");
  });

  it("formats relative dates, DOM helpers, logger, and shared reminder form helpers", () => {
    i18n.applyLanguage("en");
    const now = new Date();
    const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1, 9, 30);
    const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1, 9, 30);
    const far = new Date(2028, 4, 10, 14, 0);

    assert.equal(utils.formatHumanDate(""), "-");
    assert.equal(utils.formatHumanDate("invalid"), "-");
    assert.match(utils.formatHumanDate(now.toISOString()), /^Today at /);
    assert.match(utils.formatHumanDate(tomorrow.toISOString()), /^Tomorrow at /);
    assert.match(utils.formatHumanDate(yesterday.toISOString()), /^Yesterday at /);
    assert.ok(utils.formatHumanDate(far.toISOString()).length > 10);

    const errEl = utils.$("sf-message-error");
    utils.setFieldError(errEl, "oops");
    assert.equal(errEl.textContent, "oops");
    utils.clearErrors(document);
    assert.equal(errEl.textContent, "");

    utils.log.warn("test", "warn sample", { code: 1 });
    utils.log.error("test", "error sample");

    const errMap = {
      message: utils.$("sf-message-error"),
      target_wa: utils.$("sf-target-error"),
      recurrence: utils.$("sf-recurrence-error"),
    };
    utils.applyFieldError({ message: "bad msg", details: { field: "message" } }, errMap, () => {});
    assert.equal(errMap.message.textContent, "bad msg");
    let fallbackMsg = "";
    utils.applyFieldError(new Error("network"), errMap, (m) => {
      fallbackMsg = m;
    });
    assert.equal(fallbackMsg, "network");

    const editorEl = document.createElement("div");
    editorEl.innerHTML = "x".repeat(4001);
    const recEl = utils.$("recurrence");
    const maxRunsEl = utils.$("max-runs");
    const targetEl = utils.$("target-wa-input");
    recEl.value = "0 9 * * *";
    maxRunsEl.value = "3";
    targetEl.value = "";
    assert.equal(utils.validateReminderFields({ editorEl, recEl, maxRunsEl, targetEl, errMap }), null);
    assert.ok(errMap.message.textContent);

    editorEl.innerHTML = "Valid ping";
    assert.deepEqual(
      utils.validateReminderFields({ editorEl, recEl, maxRunsEl, targetEl, errMap }),
      { message: "Valid ping", recurrence: "0 9 * * *", max_runs: 3 },
    );
  });
});
