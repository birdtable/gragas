// The ts rules a lint cannot say, read from the manifests, the sources and the
// lint's bulk suppressions.
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { found } from "./subject.ts";

const explorer = fileURLToPath(new URL("../", import.meta.url));
const text = (file: string): string =>
  readFileSync(path.join(explorer, file), "utf8");
const json = (file: string): unknown => JSON.parse(text(file));

/** Every source file under one of explorer/'s folders, none of them built. */
function under(folder: string): string[] {
  return readdirSync(path.join(explorer, folder), {
    withFileTypes: true,
  }).flatMap((entry) => {
    const at = folder === "." ? entry.name : `${folder}/${entry.name}`;
    if (!entry.isDirectory()) return [at];
    return /^(node_modules|dist|dist-embed|coverage|\..+)$/.test(entry.name) &&
      !at.startsWith("packages/core/views/")
      ? []
      : under(at);
  });
}

const sources = found(
  under(".").filter((f) => /\.[cm]?[jt]sx?$/.test(f)),
  "explorer source",
).map((f) => ({ path: f, text: text(f) }));

const NamesSchema = z.record(z.string(), z.string()).default({});
const ManifestSchema = z.object({
  dependencies: NamesSchema,
  devDependencies: NamesSchema,
  peerDependencies: NamesSchema,
  scripts: NamesSchema,
});
type Manifest = Readonly<{
  folder: string;
  read: z.output<typeof ManifestSchema>;
}>;

const manifests: Manifest[] = [
  ".",
  ...readdirSync(path.join(explorer, "packages")).map((p) => `packages/${p}`),
].map((folder) => ({
  folder,
  read: ManifestSchema.parse(json(`${folder}/package.json`)),
}));

const declared = (m: Manifest): string[] =>
  Object.keys({
    ...m.read.dependencies,
    ...m.read.devDependencies,
    ...m.read.peerDependencies,
  });

// ts.runtime.3: one unit test runner, Vitest.
const otherRunners =
  /^(jest|mocha|ava|@jest\/.+|@types\/(jest|mocha)|@storybook\/test-runner)$/;
const runsAnother = /(^|[\s&|;])(jest|mocha|ava)(\s|$)|\bnode\b.*\s--test\b/;
const builtIn = /(from|import|require)\s*\(?\s*["']node:test["']/;
function runners(
  from: readonly Manifest[],
  files: readonly Readonly<{ path: string; text: string }>[],
): string[] {
  return [
    ...from.flatMap((m) => [
      ...declared(m)
        .filter((name) => otherRunners.test(name))
        .map((name) => `${m.folder}: ${name}`),
      ...Object.values(m.read.scripts)
        .filter((script) => runsAnother.test(script))
        .map((script) => `${m.folder}: ${script}`),
    ]),
    ...files
      .filter((f) => builtIn.test(f.text))
      .map((f) => `${f.path}: imports node:test`),
  ];
}

// ts.lint-config.1: ESLint's bulk suppressions let a suppressed file grow, so
// each file they name has a line count it may not pass.
const SuppressionsSchema = z.record(z.string(), z.unknown());
const LinesSchema = z.record(z.string(), z.int().positive());
function unpaired(
  suppressed: z.output<typeof SuppressionsSchema>,
  lines: z.output<typeof LinesSchema>,
  length: (file: string) => number,
): string[] {
  const files = Object.keys(suppressed);
  return [
    ...files.flatMap((f) => {
      const most = lines[f];
      if (most === undefined) return [`${f}: suppressed with no line count`];
      const now = length(f);
      return now > most
        ? [`${f}: ${String(now)} lines, over ${String(most)}`]
        : [];
    }),
    ...Object.keys(lines)
      .filter((f) => !files.includes(f))
      .map((f) => `${f}: a line count and no suppression`),
  ];
}

const manifest = (
  read: Readonly<Record<string, unknown>>,
): readonly Manifest[] => [{ folder: ".", read: ManifestSchema.parse(read) }];

describe("ts.runtime.3", () => {
  it("holds: Vitest is the one test runner", () => {
    expect(sources.length).toBeGreaterThan(100);
    expect(runners(manifests, sources)).toEqual([]);
  });

  it("a plant is red: another runner, its script and the built-in one", () => {
    const planted = manifest({
      devDependencies: { jest: "1" },
      scripts: { test: "node --test" },
    });
    const file = {
      path: "a.test.ts",
      text: `import t from "${["node", "test"].join(":")}";`,
    };
    expect(runners(planted, [file])).toHaveLength(3);
  });
});

describe("ts.lint-config.1", () => {
  it("holds: each suppressed file has its line count, and is within it", () => {
    expect(
      unpaired(
        SuppressionsSchema.parse(json("eslint-suppressions.json")),
        LinesSchema.parse(json("conformance/suppressed-lines.json")),
        (f) => text(f).split("\n").length - 1,
      ),
    ).toEqual([]);
  });

  it("a plant is red: no count, a grown file and a count left behind", () => {
    expect(
      unpaired({ "a.ts": {}, "b.ts": {} }, { "b.ts": 1, "c.ts": 1 }, () => 2),
    ).toEqual([
      "a.ts: suppressed with no line count",
      "b.ts: 2 lines, over 1",
      "c.ts: a line count and no suppression",
    ]);
  });
});
