// ts.packages.1 and supply.bumps.3 bind libraries, and the repository declares
// no library kind (docs/architecture.md, A2), so this test holds them for the
// four packages other code imports until the rulebook can scope a rule by path.
// What it holds today: an exports map and no legacy entry field, each entry's
// files inside the package's "files", and a version of the package's own.
// What it cannot hold yet, because no package has a unit or a build: one
// subpath per unit with no root barrel, and every entry resolving in the packed
// tarball. Both come with the first unit of each package.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const published = ["contract", "element", "plugin-docs", "plugin-portal"];

const ExportsSchema = z.record(z.string(), z.record(z.string(), z.string()));

const ManifestSchema = z.object({
  version: z.string().regex(/^\d+\.\d+\.\d+$/),
  files: z.array(z.string()).min(1),
  exports: ExportsSchema,
  publishConfig: z.object({ exports: ExportsSchema.optional() }).optional(),
  main: z.never().optional(),
  module: z.never().optional(),
  types: z.never().optional(),
});
type Manifest = z.infer<typeof ManifestSchema>;

const read = (name: string): unknown =>
  JSON.parse(
    readFileSync(
      new URL(`../packages/${name}/package.json`, import.meta.url),
      "utf8",
    ),
  );

// packed is the manifest as pnpm writes it into the tarball: publishConfig's
// exports replace the workspace's. The workspace map may name a "source"
// condition first, for the workspace's own tests and type checks to read the
// source with nothing built; the packed map names only what files holds.
export const packed = (manifest: Manifest): Manifest => ({
  ...manifest,
  exports: manifest.publishConfig?.exports ?? manifest.exports,
});

// The first target of a map's "." entry under the given conditions, in the
// map's own order, as a resolver walks it.
export function resolves(
  exports: Manifest["exports"],
  conditions: readonly string[],
): string | undefined {
  const entry = exports["."] ?? {};
  const key = Object.keys(entry).find(
    (k) => k === "default" || conditions.includes(k),
  );
  return key === undefined ? undefined : entry[key];
}

// problems says what is wrong with one package's manifest.
export function problems(manifest: Manifest): string[] {
  const out: string[] = [];
  for (const [subpath, conditions] of Object.entries(manifest.exports)) {
    if (!("types" in conditions)) out.push(`${subpath} has no types condition`);
    for (const target of Object.values(conditions)) {
      const inside = manifest.files.some((f) =>
        target.startsWith(`./${f.replace(/\/$/, "")}/`),
      );
      if (!inside) out.push(`${subpath} points at ${target}, outside files`);
    }
  }
  return out;
}

describe("a published package", () => {
  it.each(published)(
    "%s has an exports map, no legacy entry field and files that hold its entries",
    (name) => {
      const manifest = packed(ManifestSchema.parse(read(name)));
      expect(problems(manifest)).toEqual([]);
    },
  );

  it("resolves the element to its source in the workspace and to dist once packed", () => {
    const manifest = ManifestSchema.parse(read("element"));
    expect(resolves(manifest.exports, ["source", "import"])).toBe(
      "./src/index.ts",
    );
    const published = packed(manifest).exports;
    expect(resolves(published, ["source", "import"])).toBe("./dist/index.js");
    expect(resolves(published, ["import"])).toBe("./dist/index.js");
    expect(resolves(published, ["types"])).toBe(
      "./dist/types/element/src/index.d.ts",
    );
    expect(Object.keys(published["."] ?? {})).not.toContain("source");
  });

  it("refuses a legacy entry field, an entry outside files and a map without types", () => {
    const good = ManifestSchema.parse(read("contract"));
    expect(
      ManifestSchema.safeParse({ ...good, main: "./dist/index.js" }).success,
    ).toBe(false);
    expect(
      problems({
        ...good,
        exports: {
          ".": { types: "./src/index.ts", default: "./src/index.js" },
        },
      }),
    ).toHaveLength(2);
    expect(
      problems({ ...good, exports: { ".": { default: "./dist/index.js" } } }),
    ).toEqual([". has no types condition"]);
  });
});
