import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { describe, it } from "node:test";

describe("static asset integrity", () => {
  it("verifies all HTML/CSS/font references exist in web/static", () => {
    const staticRoot = path.resolve("web/static");
    const html = fs.readFileSync(path.join(staticRoot, "index.html"), "utf8");
    const refs = [...html.matchAll(/(?:href|src)="\/([^"?#]+)/g)].map((m) => m[1]);
    assert.ok(refs.length >= 3);
    for (const rel of refs) {
      assert.equal(fs.existsSync(path.join(staticRoot, rel)), true, `missing static asset: ${rel}`);
    }

    const styleCss = fs.readFileSync(path.join(staticRoot, "css/style.css"), "utf8");
    const cssImports = [...styleCss.matchAll(/@import\s+url\("\.\/([^"?#]+)/g)].map((m) => m[1]);
    assert.deepEqual(cssImports, ["tokens.css", "base.css", "components.css", "responsive.css"]);
    for (const file of cssImports) {
      assert.equal(fs.existsSync(path.join(staticRoot, "css", file)), true, `missing css layer: ${file}`);
    }

    const tokensCss = fs.readFileSync(path.join(staticRoot, "css/tokens.css"), "utf8");
    const fontRefs = [...tokensCss.matchAll(/url\("\/([^"?#]+)"\)/g)].map((m) => m[1]);
    assert.equal(fontRefs.length, 4);
    for (const fontRel of fontRefs) {
      assert.equal(fs.existsSync(path.join(staticRoot, fontRel)), true, `missing font file: ${fontRel}`);
    }
  });
});
