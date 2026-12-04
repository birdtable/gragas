// gate/plants.yaml holds to the tree (gates.plants.1): every listed plant file
// exists and has every listed plant test, by its title as the file writes it,
// and no title is listed twice. The check is a function of the list and a
// reader of files, so its own plants hand it a broken list and see it fail.
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { load } from "js-yaml";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const repo = fileURLToPath(new URL("../../", import.meta.url));

const PlantsSchema = z.object({
  plants: z
    .array(
      z.object({
        check: z.string().min(1),
        rules: z.array(z.string().regex(/^[a-z]+\.[a-z-]+\.\d+$/)),
        file: z.string().min(1),
        tests: z.array(z.string().min(1)).min(1),
      }),
    )
    .min(1),
});
type Plants = z.output<typeof PlantsSchema>;

/** The file's text, or undefined when there is no such file. */
type Reader = (path: string) => string | undefined;

const fromTree: Reader = (path) => {
  const full = `${repo}${path}`;
  return existsSync(full) ? readFileSync(full, "utf8") : undefined;
};

/** Whether `text` names `title` as a string literal of any of the three quotes. */
const names = (text: string, title: string): boolean =>
  ['"', "'", "`"].some((q) => text.includes(`${q}${title}${q}`));

/** What in the list the tree does not hold, in plain words; empty when all of it holds. */
export function unheld(list: Plants, read: Reader): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const plant of list.plants) {
    const text = read(plant.file);
    if (text === undefined) {
      out.push(`${plant.check}: no file ${plant.file}`);
      continue;
    }
    for (const title of plant.tests) {
      const key = `${plant.file}: ${title}`;
      if (seen.has(key)) out.push(`${plant.check}: "${title}" listed twice`);
      seen.add(key);
      if (!names(text, title)) {
        out.push(`${plant.check}: ${plant.file} has no test "${title}"`);
      }
    }
  }
  return out;
}

const listed = PlantsSchema.parse(
  load(readFileSync(`${repo}gate/plants.yaml`, "utf8")),
);

describe("gate/plants.yaml", () => {
  it("lists the four planted lint checks", () => {
    const rules = listed.plants.flatMap((p) => p.rules);
    for (const rule of [
      "web.tokens.3",
      "react.components.4",
      "react.components.3",
      "arch.ports.8",
    ]) {
      expect(rules).toContain(rule);
    }
  });

  it("holds to the tree: every plant file and test it lists is there", () => {
    expect(unheld(listed, fromTree)).toEqual([]);
  });
});

describe("plants", () => {
  const one = (file: string, tests: string[]): Plants => ({
    plants: [{ check: "a check", rules: [], file, tests }],
  });
  const tree: Reader = (path) =>
    path === "t.test.ts" ? 'it("fails a thing", () => {});\n' : undefined;

  it("a listed test the file does not have fails the list", () => {
    expect(unheld(one("t.test.ts", ["fails another thing"]), tree)).toEqual([
      'a check: t.test.ts has no test "fails another thing"',
    ]);
  });

  it("a listed file that is not there fails the list", () => {
    expect(unheld(one("gone.test.ts", ["fails a thing"]), tree)).toEqual([
      "a check: no file gone.test.ts",
    ]);
  });

  it("a test listed twice fails the list", () => {
    expect(
      unheld(one("t.test.ts", ["fails a thing", "fails a thing"]), tree),
    ).toEqual(['a check: "fails a thing" listed twice']);
  });

  it("a title only inside other words does not count", () => {
    expect(unheld(one("t.test.ts", ["a thing"]), tree)).toHaveLength(1);
  });

  it("passes a list the tree holds (the control for the plants above)", () => {
    expect(unheld(one("t.test.ts", ["fails a thing"]), tree)).toEqual([]);
  });
});
