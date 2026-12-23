// A DOM shim is no dependency (web.testing.15): neither a package.json nor the
// lockfile brings in jsdom, happy-dom or a like one. The component tests run in
// real engines (vitest.config.ts).
import { globSync, readFileSync } from "node:fs";
import { matchesGlob } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import * as z from "zod";

const explorer = fileURLToPath(new URL("../", import.meta.url));

const shim = /(^|[@/-])(jsdom|happy-dom|linkedom|domino)($|[/-])/;

/** The shims a package.json names, under any of its dependency lists. */
function declared(text: string): string[] {
  const manifest: unknown = JSON.parse(text);
  return Object.entries(Object(manifest))
    .filter(([key]) => /dependencies$|^overrides$|^resolutions$/i.test(key))
    .flatMap(([, names]) => Object.keys(Object(names)))
    .filter((name) => shim.test(name));
}

/** The shims a lockfile installs: its package and snapshot keys. A peer a
 * library only allows is no key, and is not installed. */
function installed(lockfile: string): string[] {
  return [...lockfile.matchAll(/^ {2}'?(@?[^@\s':][^@\s':]*)@/gm)]
    .map((match) => String(match[1]))
    .filter((name) => shim.test(name));
}

const read = (file: string): string =>
  readFileSync(`${explorer}${file}`, "utf8");

describe("no DOM shim is a dependency (web.testing.15)", () => {
  const manifests = globSync(["package.json", "packages/*/package.json"], {
    cwd: explorer,
  });

  test("in no package.json", () => {
    expect(manifests.length).toBeGreaterThan(5);
    expect(manifests.flatMap((file) => declared(read(file)))).toEqual([]);
  });

  test("and none installed by the lockfile", () => {
    const lockfile = read("pnpm-lock.yaml");
    expect(lockfile).toContain("\n  react@");
    expect(installed(lockfile)).toEqual([]);
  });

  test.each([
    "jsdom",
    "happy-dom",
    "linkedom",
    "@types/jsdom",
    "global-jsdom",
    "@happy-dom/global-registrator",
    "@mixmark-io/domino",
  ])("refuses %s", (name) => {
    expect(
      declared(JSON.stringify({ devDependencies: { [name]: "1.0.0" } })),
    ).toEqual([name]);
    const quoted = name.startsWith("@") ? `'${name}@1.0.0'` : `${name}@1.0.0`;
    expect(installed(`packages:\n\n  ${quoted}:\n`)).toEqual([name]);
  });

  test("leaves a peer a library only allows", () => {
    expect(installed("    peerDependencies:\n      jsdom: '*'\n")).toEqual([]);
  });
});

interface Project {
  readonly include: readonly string[];
  readonly environment: unknown;
  readonly browser: boolean;
}

const RunSchema = z.looseObject({
  include: z.array(z.string()).optional(),
  environment: z.string().optional(),
  browser: z.looseObject({ enabled: z.boolean().optional() }).optional(),
});
const ConfigSchema = z.looseObject({
  test: RunSchema.extend({
    projects: z.array(z.looseObject({ test: RunSchema })).optional(),
  }),
});

const LoadedSchema = z.looseObject({ default: z.unknown() });

/** What a project with no include of its own runs. */
const defaultInclude = "**/*.{test,spec}.?(c|m)[jt]s?(x)";

/** The projects a config's default export runs. */
function projects(config: unknown): Project[] {
  const { test: root } = ConfigSchema.parse(config);
  const runs = root.projects?.map((entry) => entry.test) ?? [root];
  return runs.map((run) => ({
    include: run.include ?? [defaultInclude],
    environment: run.environment,
    browser: run.browser?.enabled === true,
  }));
}

/** What runs a component test outside a real engine. */
function outside(all: Project[], components: readonly string[]): string[] {
  const shimmed = all
    .filter((p) => p.environment !== undefined && p.environment !== "node")
    .map((p) => `environment ${p.environment ?? ""}`);
  const elsewhere = components.filter((file) => {
    const runs = all.filter((p) =>
      p.include.some((pattern) => matchesGlob(file, pattern)),
    );
    return runs.length === 0 || runs.some((p) => !p.browser);
  });
  return [...shimmed, ...elsewhere];
}

describe("component tests run in a real engine (web.testing.15)", () => {
  const under = (pattern: string): string[] =>
    globSync(pattern, {
      cwd: explorer,
      exclude: ["**/node_modules/**", "**/dist/**"],
    });

  async function every(): Promise<Project[]> {
    const all: Project[] = [];
    for (const file of [
      "vitest.config.ts",
      ...under("packages/*/vitest.config.ts"),
    ]) {
      const loaded = LoadedSchema.parse(await import(`${explorer}${file}`));
      const folder = file.slice(0, -"vitest.config.ts".length);
      for (const p of projects(loaded.default)) {
        all.push({ ...p, include: p.include.map((i) => `${folder}${i}`) });
      }
    }
    return all;
  }

  test("each component test is in a browser project, and none in a shim", async () => {
    const components = under("packages/**/*.test.tsx");
    expect(components.length).toBeGreaterThan(20);
    expect(outside(await every(), components)).toEqual([]);
  });

  test("and no test file names an environment of its own", () => {
    const named = under("{test,browser,packages}/**/*.test.{ts,tsx}").filter(
      (file) =>
        /^\s*(\/\/|\/?\*+)\s*@(vitest|jest)-environment\b/m.test(read(file)),
    );
    expect(named).toEqual([]);
  });

  test.each([
    [{ environment: "jsdom", browser: true }, ["environment jsdom"]],
    [{ environment: "node", browser: false }, ["a.test.tsx"]],
  ])("refuses a project set as %o", (set, found) => {
    const config = {
      test: {
        projects: [
          {
            test: {
              include: ["*.test.tsx"],
              environment: set.environment,
              browser: { enabled: set.browser },
            },
          },
        ],
      },
    };
    expect(outside(projects(config), ["a.test.tsx"])).toEqual(found);
  });

  test("judges a project with no include by the default one", () => {
    const config = { test: { projects: [{ test: {} }] } };
    expect(outside(projects(config), ["a.test.tsx"])).toEqual(["a.test.tsx"]);
  });
});
