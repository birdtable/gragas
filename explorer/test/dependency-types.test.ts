// Holds ts.type-safety.8: a direct dependency of the explorer's workspace ships
// its own types, or the lock holds its types package, unless it is a command that
// offers nothing to import. It reads each installed
// manifest, so it follows the install the gate holds to the lock.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const root = fileURLToPath(new URL("../", import.meta.url));

const DependenciesSchema = z.record(z.string(), z.string()).default({});
const WorkspaceSchema = z.object({
  dependencies: DependenciesSchema,
  devDependencies: DependenciesSchema,
});
const InstalledSchema = z.object({
  types: z.string().optional(),
  typings: z.string().optional(),
  main: z.string().optional(),
  exports: z.unknown().optional(),
  module: z.unknown().optional(),
  browser: z.unknown().optional(),
  bin: z.unknown().optional(),
});

interface Dependency {
  readonly name: string;
  readonly manifest: z.output<typeof InstalledSchema>;
  /** Whether the package has the file. */
  readonly has: (file: string) => boolean;
}

/** Whether an exports map names types under any of its conditions. */
function exportsTypes(value: unknown): boolean {
  if (typeof value !== "object" || value === null) return false;
  const entries: [string, unknown][] = Object.entries(value);
  return entries.some(([key, inner]) => key === "types" || exportsTypes(inner));
}

/**
 * Whether a package is a command and nothing else: it has a bin and names no
 * entry, so it brings no `any` in through an import. The type check refuses a
 * deep import of its untyped files.
 */
function commandOnly({ manifest, has }: Dependency): boolean {
  const { bin, main, module, browser, exports } = manifest;
  return (
    bin !== undefined &&
    main === undefined &&
    module === undefined &&
    browser === undefined &&
    exports === undefined &&
    !has("index.js")
  );
}

function shipsTypes({ manifest, has }: Dependency): boolean {
  if (manifest.types !== undefined || manifest.typings !== undefined) {
    return true;
  }
  // the compiler also takes the declaration file beside the entry
  const entry = (manifest.main ?? "index.js").replace(/\.[cm]?js$/, "");
  return exportsTypes(manifest.exports) || has(`${entry}.d.ts`);
}

/** The dependencies with no types of their own and none in the lock. */
function untyped(deps: readonly Dependency[], lock: string): string[] {
  const bare = deps.filter((dep) => {
    const types = dep.name.startsWith("@")
      ? dep.name.slice(1).replace("/", "__")
      : dep.name;
    return (
      !commandOnly(dep) &&
      !shipsTypes(dep) &&
      !lock.includes(`\n  '@types/${types}@`)
    );
  });
  return [...new Set(bare.map((dep) => dep.name))];
}

const json = (file: string): unknown => JSON.parse(readFileSync(file, "utf8"));

function direct(folder: string): Dependency[] {
  const workspace = WorkspaceSchema.parse(json(join(folder, "package.json")));
  return Object.entries({
    ...workspace.dependencies,
    ...workspace.devDependencies,
  })
    .filter(
      ([name, version]) =>
        !version.startsWith("workspace:") && !name.startsWith("@types/"),
    )
    .map(([name]) => {
      const at = join(folder, "node_modules", name, "package.json");
      return {
        name,
        manifest: InstalledSchema.parse(json(at)),
        has: (file: string) => existsSync(join(dirname(at), file)),
      };
    });
}

const folders = [
  root,
  ...readdirSync(join(root, "packages")).map((n) => join(root, "packages", n)),
];

describe("dependency types", () => {
  it("every direct dependency has types", () => {
    const deps = folders.flatMap(direct);
    expect(deps.length).toBeGreaterThan(0);
    expect(
      untyped(deps, readFileSync(join(root, "pnpm-lock.yaml"), "utf8")),
    ).toEqual([]);
  });

  const dep = (
    name: string,
    manifest: Dependency["manifest"],
    files: string[] = [],
  ): Dependency => ({ name, manifest, has: (f) => files.includes(f) });

  it("fails one that has neither", () => {
    expect(
      untyped([dep("a", { main: "lib/a.js" }, ["index.d.ts"])], ""),
    ).toEqual(["a"]);
  });

  it("asks no types of a command that offers nothing to import", () => {
    expect(untyped([dep("a", { bin: "bin/a.js" })], "")).toEqual([]);
    expect(
      untyped(
        [
          dep("b", { bin: "b.js", main: "lib/b.js" }),
          dep("c", { bin: "c.js", exports: "./lib/c.js" }),
          dep("d", { bin: "d.js" }, ["index.js"]),
          dep("e", { bin: "e.js", module: "lib/e.js" }),
          dep("f", { bin: "f.js", browser: "lib/f.js" }),
        ],
        "",
      ),
    ).toEqual(["b", "c", "d", "e", "f"]);
  });

  it("takes types from the manifest, the entry's side or the lock", () => {
    const lock = "packages:\n\n  '@types/s__d@1.0.0':\n";
    expect(
      untyped(
        [
          dep("a", { types: "a.d.ts" }),
          dep("b", { exports: { ".": { import: { types: "./b.d.ts" } } } }),
          dep("c", { main: "lib/c.cjs" }, ["lib/c.d.ts"]),
          dep("@s/d", {}),
        ],
        lock,
      ),
    ).toEqual([]);
  });
});
