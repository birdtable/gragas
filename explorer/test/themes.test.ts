// The journeys run in both themes (web.testing.1): one browser project runs
// every one of them where the system asks for light, the default, and another
// where it asks for dark (standalone/test/dark-scheme.ts holds that it does).
// The journeys that drive a page from outside it run once for each scheme.
// Holds web.testing.1.
import { globSync, readFileSync } from "node:fs";
import { join, matchesGlob } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import * as z from "zod";
import config from "../vitest.config.ts";

const explorer = fileURLToPath(new URL("../", import.meta.url));
const journeys = globSync("packages/*/test/*journey.test.tsx", {
  cwd: explorer,
});
const dark = "./packages/standalone/test/dark-scheme.ts";
const outside = globSync("packages/*/test/*journey.test.ts", {
  cwd: explorer,
});

/** Whether a journey from outside runs in each scheme, under the guard. */
const guarded = (source: string): boolean =>
  [
    /= outsideRuns\(/,
    /describe\.each\(runs\)/,
    /colorScheme: scheme\b/,
    /= guard\(import\.meta\.filename\)/,
    /watched\.watch\(page\)/,
  ].every((part) => part.test(source));

const RunSchema = z.looseObject({
  include: z.array(z.string()).optional(),
  setupFiles: z.array(z.string()).optional(),
});
type Run = z.infer<typeof RunSchema>;
const ConfigSchema = z.looseObject({
  test: z.looseObject({
    projects: z.array(z.looseObject({ test: RunSchema })),
  }),
});

/** The journeys no project runs light, and those none runs dark. */
function missing(runs: readonly Run[], files: readonly string[]): string[] {
  return (["light", "dark"] as const).flatMap((theme) => {
    const inTheme = runs.filter(
      (run) => (run.setupFiles?.includes(dark) === true) === (theme === "dark"),
    );
    return files
      .filter(
        (file) =>
          !inTheme.some((run) =>
            run.include?.some((glob) => matchesGlob(file, glob)),
          ),
      )
      .map((file) => `${theme}: ${file}`);
  });
}

describe("every journey runs in light and in dark (web.testing.1)", () => {
  const runs = ConfigSchema.parse(config).test.projects.map((p) => p.test);

  test("there are journeys", () => {
    // A floor at today's count: a journey the glob loses is red.
    expect(journeys.length).toBeGreaterThan(9);
  });

  test("each is run by a project of each theme", () => {
    expect(missing(runs, journeys)).toEqual([]);
  });

  test("the journeys from outside run in both, under the one guard", () => {
    expect(outside.length).toBeGreaterThanOrEqual(2);
    expect(
      outside.filter((f) => !guarded(readFileSync(join(explorer, f), "utf8"))),
    ).toEqual([]);
    expect(guarded("const runs = outsideRuns(engines);")).toBe(false);
  });

  test("fails its plant: a journey one theme alone runs", () => {
    const planted = [
      { include: ["a/*.test.tsx"] },
      { include: ["a/one.test.tsx"], setupFiles: [dark] },
    ];
    expect(missing(planted, ["a/one.test.tsx", "a/two.test.tsx"])).toEqual([
      "dark: a/two.test.tsx",
    ]);
  });
});
