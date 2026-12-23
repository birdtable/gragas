// web.testing.7: conformance/matrix.json lists the screens, sizes, themes and
// states, and each sweep takes its cells from it (packages/core/test/matrix.ts).
// A screen or a story the matrix lacks, one it lists that is gone, and a sweep
// that names a size of its own are red.
import { readdirSync, readFileSync } from "node:fs";
import { basename, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import {
  MatrixSchema,
  type Matrix,
} from "../packages/core/test/matrix-schema.ts";
import { viewIds } from "../packages/standalone/src/views.ts";
import { found } from "./subject.ts";

const explorer = fileURLToPath(new URL("..", import.meta.url));
const read = (file: string): string => readFileSync(explorer + file, "utf8");

const matrix = MatrixSchema.parse(JSON.parse(read("conformance/matrix.json")));

/** Each screen's stories, from its story file. Parts are no screens. */
const stories = new Map(
  found(
    readdirSync(explorer + "packages", {
      recursive: true,
      encoding: "utf8",
    }).flatMap((path) => {
      const screen = basename(dirname(path));
      const kind = basename(dirname(dirname(path)));
      if (
        !path.endsWith(".stories.tsx") ||
        !["views", "src"].includes(kind) ||
        path.includes("node_modules")
      )
        return [];
      const names = read(`packages/${path}`).matchAll(/^export const (\w+)/gm);
      return [[screen, [...names].map((m) => m[1] ?? "")] as const];
    }),
    "screen's story file",
  ),
);

const files: Readonly<Record<keyof Matrix["sweeps"], string>> = {
  "axe-sweep": "packages/standalone/test/axe-sweep.test.tsx",
  "keyboard-sweep": "packages/standalone/test/keyboard-sweep.test.tsx",
  "focus-sweep": "packages/standalone/test/focus-sweep.test.tsx",
  stories: "packages/core/views/stories.test.tsx",
  narrow: "packages/core/views/narrow.test.tsx",
  "here-states": "packages/standalone/test/here-states.test.tsx",
};

function screenFaults(
  screens: Matrix["screens"],
  drawn: ReadonlyMap<string, readonly string[]>,
): string[] {
  const faults: string[] = [];
  for (const [screen, names] of drawn) {
    const listed = screens[screen];
    if (listed === undefined) {
      faults.push(`${screen}: the matrix lacks the screen`);
      continue;
    }
    faults.push(
      ...names
        .filter((n) => !listed.includes(n))
        .map((n) => `${screen}: the matrix lacks ${n}`),
      ...listed
        .filter((n) => !names.includes(n))
        .map((n) => `${screen}: no story is ${n}`),
    );
  }
  return [
    ...faults,
    ...Object.keys(screens)
      .filter((s) => !drawn.has(s))
      .map((s) => `${s}: no screen has stories by that name`),
  ];
}

/** A width written as a number, but the runner's own 414 it is put back to. */
function sizeFaults(file: string, text: string): string[] {
  const own = [
    ...text.matchAll(/\bviewport\(\s*(?!414\b)\d+/g),
    ...text.matchAll(/\bwidth:\s*\d{3,}/g),
    ...text.matchAll(/\[\s*(?:1440|390|320)\s*[,\]]/g),
  ];
  return [
    ...own.map((m) => `${file}: ${m[0]} is a size of its own`),
    ...(text.includes('test/matrix.ts"')
      ? []
      : [`${file}: does not read the matrix`]),
  ];
}

describe("the matrix", () => {
  it("has every screen and every state's story, and no other", () => {
    expect(screenFaults(matrix.screens, stories)).toEqual([]);
    expect(Object.keys(matrix.screens).sort()).toEqual(
      [...viewIds, "here"].sort(),
    );
  });

  it("is where every sweep's sizes are from", () => {
    expect(Object.values(files).flatMap((f) => sizeFaults(f, read(f)))).toEqual(
      [],
    );
    expect(
      readdirSync(explorer + "packages/standalone/test").filter(
        (f) =>
          f.endsWith("-sweep.test.tsx") &&
          !Object.values(files).some((path) => path.endsWith(`/${f}`)),
      ),
    ).toEqual([]);
  });

  it("cuts a theme's sizes only where it says why", () => {
    const cut = Object.entries(matrix.sweeps)
      .filter(([, t]) => t.light.join() !== t.dark.join())
      .map(([name]) => name);
    expect(Object.keys(matrix.cuts)).toEqual(cut);
    for (const t of Object.values(matrix.sweeps)) {
      expect(t.light).toEqual(expect.arrayContaining(t.dark));
    }
  });

  it("draws the atlas's widths and schemes", () => {
    const atlas = z
      .object({ widths: z.array(z.number()), schemes: z.array(z.string()) })
      .parse(JSON.parse(read("conformance/atlas.json")));
    expect(atlas).toEqual({
      widths: [matrix.sizes.wide, matrix.sizes.phone],
      schemes: matrix.themes,
    });
  });
});

describe("the matrix's check (the plants)", () => {
  const screens = { rules: ["Default", "Gone"], old: ["Default"] };
  const drawn = new Map([
    ["rules", ["Default", "Stale"]],
    ["new", ["Default"]],
  ]);

  it("fails a screen or a story on one side only", () => {
    expect(screenFaults(screens, drawn)).toEqual([
      "rules: the matrix lacks Stale",
      "rules: no story is Gone",
      "new: the matrix lacks the screen",
      "old: no screen has stories by that name",
    ]);
  });

  it.each([
    "page.viewport(768, 900)",
    "const o = { width: 768 }",
    "for (const width of [1440, 390])",
  ])("fails a size of a sweep's own: %s", (line) => {
    expect(sizeFaults("a", `from "test/matrix.ts";\n${line}`)).toHaveLength(1);
  });

  it("fails a sweep that does not read the matrix", () => {
    expect(sizeFaults("a", "")).toEqual(["a: does not read the matrix"]);
  });
});
