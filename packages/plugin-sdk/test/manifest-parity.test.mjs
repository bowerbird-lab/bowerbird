import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { validatePluginManifest } from "../dist/index.js";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const cases = JSON.parse(
  fs.readFileSync(path.join(__dirname, "manifest-cases.json"), "utf8"),
);

for (const tc of cases) {
  test(`manifest parity: ${tc.name}`, () => {
    const res = validatePluginManifest(tc.manifest);
    assert.equal(
      res.valid,
      tc.valid,
      `expected valid=${tc.valid}, got valid=${res.valid} (errors=${JSON.stringify(res.errors)})`,
    );
  });
}
