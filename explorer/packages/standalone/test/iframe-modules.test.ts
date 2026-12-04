// The gate over the iframe output (A53, S38): its module listing holds no
// module of the here view and holds compose-embed.ts, not compose.ts. A
// planted build that imports a here module turns it red; the clean build is
// the control. The element and plugin outputs join this listing when their
// builds land.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeAll, expect, test } from "vitest";
import { hereModules } from "./module-list.ts";
import { buildPage } from "./page-checks.ts";

const config = (name: string): string =>
  fileURLToPath(new URL(name, import.meta.url));

function listing(out: string): string[] {
  const read: unknown = JSON.parse(
    readFileSync(join(out, "modules.json"), "utf8"),
  );
  return Array.isArray(read) ? read.map(String) : [];
}

let clean: string[] = [];
let planted: string[] = [];
beforeAll(async () => {
  const [a, b] = await Promise.all([
    buildPage(config("embed-listed.config.ts")),
    buildPage(config("embed-planted.config.ts")),
  ]);
  clean = listing(a);
  planted = listing(b);
}, 120_000);

test("the listing is the build's: it holds the entry and the views", () => {
  expect(
    clean.some((id) => id.endsWith("/standalone/src/entry-embed.ts")),
  ).toBe(true);
  expect(clean.some((id) => id.includes("/core/views/rules/"))).toBe(true);
});

test("the iframe output holds no module of the here view", () => {
  expect(hereModules(clean)).toEqual([]);
});

test("the iframe output is composed by compose-embed.ts, not compose.ts", () => {
  expect(
    clean.some((id) => id.endsWith("/standalone/src/compose-embed.ts")),
  ).toBe(true);
  expect(clean.some((id) => id.endsWith("/standalone/src/compose.ts"))).toBe(
    false,
  );
});

test("the planted build that imports a here module is caught", () => {
  expect(hereModules(planted)).toEqual([
    expect.stringMatching(/\/standalone\/src\/here\/planted\.ts$/),
  ]);
});
