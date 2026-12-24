// The gate over the iframe output (A53, S38): its module listing holds
// compose-embed.ts, not compose.ts.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { beforeAll, expect, test } from "vitest";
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
beforeAll(async () => {
  clean = listing(await buildPage(config("embed-listed.config.ts")));
}, 120_000);

test("the listing is the build's: it holds the entry and the views", () => {
  expect(
    clean.some((id) => id.endsWith("/standalone/src/entry-embed.ts")),
  ).toBe(true);
  expect(clean.some((id) => id.includes("/core/views/rules/"))).toBe(true);
});

test("the iframe output is composed by compose-embed.ts, not compose.ts", () => {
  expect(
    clean.some((id) => id.endsWith("/standalone/src/compose-embed.ts")),
  ).toBe(true);
  expect(clean.some((id) => id.endsWith("/standalone/src/compose.ts"))).toBe(
    false,
  );
});
