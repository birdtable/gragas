// No variable is read at run time (react.config.1): the build's names are read
// in a package's env.ts, once and typed, and nowhere else.
// Holds part of web.delivery.8.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { expect, test } from "vitest";
import { readBuild } from "../src/env.ts";

const packages = fileURLToPath(new URL("../..", import.meta.url));

/** Every source a build can ship: no test, story, fixture or config. */
const shipped = readdirSync(packages, { recursive: true })
  .map(String)
  .filter(
    (f) =>
      /\.tsx?$/.test(f) &&
      !/(^|\W)(node_modules|dist|test|fixtures)\W/.test(f) &&
      !/\.(test|stories|config|d)\.tsx?$/.test(f),
  );

const schemas = [
  join("element", "src", "env.ts"),
  join("standalone", "src", "env.ts"),
];
const reads = (text: string): boolean =>
  /import\.meta\.env|process\.env/.test(text);
const address = (text: string): boolean => /["'`](https?|wss?):\/\//.test(text);

function holding(found: (text: string) => boolean): string[] {
  return shipped.filter((f) => found(readFileSync(join(packages, f), "utf8")));
}

test("only a package's env.ts reads import.meta.env or process.env", () => {
  expect(reads("const a = import.meta.env.X;")).toBe(true);
  expect(shipped).toContain(join("core", "index.ts"));
  expect(holding(reads).sort()).toEqual(schemas);
});

test("no shipped source holds an address of its own", () => {
  expect(address('fetch("https://api.test/v1")')).toBe(true);
  expect(address('const b = found ?? "http://localhost:1";')).toBe(true);
  expect(holding(address)).toEqual([]);
});

test("the schema reads the one name, and refuses a value that is not a URL", () => {
  expect(readBuild({}).dataBase).toBeUndefined();
  expect(
    readBuild({ VITE_GRAGAS_DATA_BASE: "https://x.test/d/" }).dataBase,
  ).toBe("https://x.test/d/");
  expect(() => readBuild({ VITE_GRAGAS_DATA_BASE: "not a url" })).toThrow();
});
