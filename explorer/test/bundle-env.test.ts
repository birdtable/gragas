// No environment file is there for the bundler to inline, no config widens
// what it inlines, and the sources read the two build names and no other
// (web.delivery.9).
import { readdirSync, readFileSync } from "node:fs";
import { basename } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, it } from "vitest";

const explorer = fileURLToPath(new URL("../", import.meta.url));

const names = ["VITE_GRAGAS_DATA_BASE", "VITE_GRAGAS_VERSION"];

const skipped = new Set(["node_modules", "dist", "dist-embed", "test"]);

function files(dir: string, prefix = ""): string[] {
  return readdirSync(`${dir}${prefix}`, { withFileTypes: true }).flatMap(
    (entry) => {
      const path = `${prefix}${entry.name}`;
      if (!entry.isDirectory()) return [path];
      return skipped.has(entry.name) ? [] : files(dir, `${path}/`);
    },
  );
}

/** What could put a secret into a bundle, in the files given by path. */
function inlined(tree: ReadonlyMap<string, () => string>): string[] {
  return [...tree].flatMap(([path, read]) => {
    if (basename(path).startsWith(".env")) return [`${path}: an env file`];
    if (/(^|\/)vite[^/]*\.config\.ts$/.test(path)) {
      return /\benv(Prefix|Dir)\b/.test(read())
        ? [`${path}: widens what is inlined`]
        : [];
    }
    if (!/\/src\/.*\.tsx?$/.test(path)) return [];
    return [...read().matchAll(/\bVITE_[A-Z0-9_]+/g)]
      .filter(([name]) => !names.includes(name))
      .map(([name]) => `${path}: reads ${name}`);
  });
}

const tree = new Map(
  files(explorer).map((path) => [
    path,
    () => readFileSync(`${explorer}${path}`, "utf8"),
  ]),
);

it("finds nothing that could inline a secret", () => {
  expect(tree.has("packages/element/src/env.ts")).toBe(true);
  expect(inlined(tree)).toEqual([]);
});

it("names each of three planted faults (the plants)", () => {
  const planted = new Map([
    ["packages/x/.env.production", () => ""],
    ["packages/x/vite.config.ts", () => 'export default { envPrefix: "" };'],
    ["packages/x/src/a.ts", () => "import.meta.env.VITE_TOKEN"],
  ]);
  expect(inlined(planted)).toEqual([
    "packages/x/.env.production: an env file",
    "packages/x/vite.config.ts: widens what is inlined",
    "packages/x/src/a.ts: reads VITE_TOKEN",
  ]);
});
