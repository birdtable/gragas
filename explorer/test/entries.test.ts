// ts.modules.4: every exported entry of every package is imported in a process
// of its own (import-entry.ts), and reading a file or the environment, opening a
// socket, or starting a timer or a process at import is red. So is a browser
// global, which plain Node does not have, and a style from an entry that is not
// listed as bringing its styles.
import { execFile } from "node:child_process";
import {
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import * as z from "zod";
import { found } from "./subject.ts";

const explorer = fileURLToPath(new URL("..", import.meta.url));
const child = join(explorer, "test", "import-entry.ts");

/** The entries whose modules bring their stylesheets to the bundler. */
const styled = [
  "@gragas/core/parts",
  "@gragas/core/views",
  "@gragas/core/views/attention",
  "@gragas/core/views/changelog",
  "@gragas/core/views/coverage",
  "@gragas/core/views/health",
  "@gragas/core/views/relations",
  "@gragas/core/views/rulebooks",
  "@gragas/core/views/rule",
  "@gragas/core/views/standing",
  "@gragas/core/views/styles",
  "@gragas/core/views/terms",
  "@gragas/core/views/tools",
  "@gragas/element",
  "@gragas/plugin-docs",
  "@gragas/plugin-portal",
];

/** What an entry does at import and may, with the reason. */
const allowed: Readonly<Record<string, readonly string[]>> = {
  // The fixtures are for tests; their mock server's logger reads DEBUG.
  "@gragas/contract/fixtures": ["environment read: DEBUG"],
  "@gragas/contract/fixtures/answers": ["environment read: DEBUG"],
};

const ManifestSchema = z.object({
  name: z.string(),
  exports: z
    .record(
      z.string(),
      z.union([
        z.string(),
        z.object({ source: z.string().optional(), default: z.string() }),
      ]),
    )
    .default({}),
});

// The contract is built before the tests run; every other package is read from
// its sources, so no stale build answers for it.
function fileOf(folder: string, name: string, target: string): string {
  const source =
    name === "@gragas/contract"
      ? target
      : target.replace(/^\.\/dist\/(.*)\.js$/, "./src/$1.ts");
  return join(explorer, "packages", folder, source);
}

const entries = found(
  readdirSync(join(explorer, "packages")).flatMap((folder) => {
    const { name, exports } = ManifestSchema.parse(
      JSON.parse(
        readFileSync(
          join(explorer, "packages", folder, "package.json"),
          "utf8",
        ),
      ),
    );
    return Object.entries(exports).flatMap(([key, to]) => {
      const target = typeof to === "string" ? to : (to.source ?? to.default);
      // A stylesheet entry runs nothing when it is imported.
      if (target.endsWith(".css")) return [];
      return [
        {
          entry: name + key.slice(1),
          file: fileOf(folder, name, target),
        },
      ];
    });
  }),
  "exported entry",
);

const ReportSchema = z.object({
  found: z.array(z.string()),
  styles: z.array(z.string()),
});

async function imported(
  file: string,
  hook = child,
): Promise<z.output<typeof ReportSchema>> {
  const { stdout } = await promisify(execFile)(
    process.execPath,
    ["--conditions=source", hook, file],
    { env: { PATH: process.env["PATH"], NODE_ENV: "production" } },
  );
  return ReportSchema.parse(JSON.parse(stdout));
}

describe("an exported entry", () => {
  it.concurrent.each(entries)(
    "$entry does nothing at import",
    { timeout: 60_000 },
    async ({ entry, file }) => {
      const report = await imported(file);
      expect(report.found).toEqual(allowed[entry] ?? []);
      expect(report.styles.length > 0).toBe(styled.includes(entry));
    },
  );

  it("is one that the lists name", () => {
    const names = entries.map((e) => e.entry);
    expect(
      [...styled, ...Object.keys(allowed)].filter((n) => !names.includes(n)),
    ).toEqual([]);
  });
});

describe("the import hook (the plants)", () => {
  let scratch = "";
  beforeAll(() => {
    scratch = mkdtempSync(join(tmpdir(), "gragas-entries-"));
    writeFileSync(join(scratch, "package.json"), '{ "type": "module" }\n');
    writeFileSync(join(scratch, "plant.css"), "p {}\n");
  });
  afterAll(() => {
    rmSync(scratch, { recursive: true, force: true });
  });

  const plant = (name: string, text: string): string => {
    const file = join(scratch, `${name}.ts`);
    writeFileSync(file, `${text}\nexport {};\n`);
    return file;
  };

  it.each([
    ["environment", "process.env.HOME;", "environment read: HOME"],
    [
      "file",
      'import { readFileSync } from "node:fs";\nreadFileSync("package.json");',
      "file read: readFileSync",
    ],
    ["timer", "setTimeout(() => 0, 0);", "timer: setTimeout"],
    ["network", 'fetch("data:text/plain,x").catch(() => 0);', "network: fetch"],
    [
      "process",
      'import { spawnSync } from "node:child_process";\nspawnSync(process.execPath, ["-v"]);',
      "child process: spawnSync",
    ],
  ])("records a planted %s", async (name, text, fault) => {
    expect((await imported(plant(name, text))).found).toContain(fault);
  });

  // Red where the hook does not know its own frames: every call of Node's and
  // of the compiler's would count.
  it("records nothing for a module that does nothing", async () => {
    const file = plant("idle", "const a = 1;");
    expect(await imported(file)).toEqual({ found: [], styles: [] });
  });

  // The same from a folder with a space, where a path and a URL differ.
  it("records nothing for that module from a folder with a space", async () => {
    const folder = join(scratch, "a b");
    mkdirSync(folder);
    symlinkSync(
      join(explorer, "node_modules"),
      join(folder, "node_modules"),
      "junction",
    );
    const hook = join(folder, "import-entry.ts");
    copyFileSync(child, hook);
    const file = plant("spaced", "const a = 1;");
    expect(await imported(file, hook)).toEqual({ found: [], styles: [] });
  });

  it("lists a planted style", async () => {
    const file = plant("style", 'import "./plant.css";');
    expect((await imported(file)).styles).toEqual(["plant.css"]);
  });

  it.each(["window", "document", "navigator", "localStorage"])(
    "fails on a planted %s",
    async (name) => {
      await expect(
        imported(plant(name, `${name}.toString();`)),
      ).rejects.toThrow(`${name} is not defined`);
    },
  );
});
