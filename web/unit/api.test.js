import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { mockResponse, setupDOM } from "./helpers/dom.js";

setupDOM();

const { authApi, waApi, remindersApi } = await import("../static/js/api.js");

describe("api.js", () => {
  it("builds URLs, headers, and propagates structured errors", async () => {
    const calls = [];
    const origFetch = globalThis.fetch;
    globalThis.fetch = async (url, opts) => {
      calls.push({ url, opts });
      if (opts?.method === "DELETE") return mockResponse(204, "");
      return mockResponse(200, { ok: true });
    };

    try {
      await remindersApi.list({ limit: 15, cursor: "c1", search: "hi", sortBy: "time", sortOrder: "desc" }, undefined, '"etag"');
      assert.match(calls[0].url, /limit=15&cursor=c1&search=hi&sortBy=time&order=desc/);
      assert.equal(calls[0].opts.headers["If-None-Match"], '"etag"');

      await remindersApi.create({ message: "m" });
      await remindersApi.update("1", { message: "u" });
      await remindersApi.toggle("1");
      assert.equal(await remindersApi.remove("1"), null);
      assert.equal(await remindersApi.removeAll(), null);

      await authApi.session();
      await authApi.login({ username: "a" });
      await authApi.logout();
      await waApi.status();
      await waApi.groups();
      await waApi.contacts();
      await waApi.unlink();

      globalThis.fetch = async () => mockResponse(400, { error: "Boom", details: { field: "recurrence" } });
      await assert.rejects(() => remindersApi.create({}), (err) => err.message === "Boom" && err.details.field === "recurrence");
    } finally {
      globalThis.fetch = origFetch;
    }
  });
});
