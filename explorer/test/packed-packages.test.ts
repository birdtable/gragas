// What each of the four packages other code imports would hold on a registry:
// each is built by its own build script and packed by pnpm, and every file of
// its archive is on the list below, by name. A file that is on no list, a
// source, a test, a build's own notes, turns this red, and so does a listed
// file the archive lacks. A new module of the contract is a new line here.
//
// The archives are run too, as a project that installed them: the contract
// parses the fixture bundle, the element registers in a plain page in each
// engine, and no entry does anything at import.
//
// Nothing is published and no network is used. The build and the archives are
// written to a copy of the workspace under the system's temp folder, since a
// member that writes under explorer/ while the typecheck's write-nothing guard
// runs beside it makes that guard red.
import { execFile } from "node:child_process";
import {
  appendFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { basename, dirname, extname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { chromium, webkit } from "playwright";
import ts from "typescript";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import * as z from "zod";
import {
  CURRENT_MAJOR,
  CURRENT_MINOR,
} from "../packages/contract/src/version.gen.ts";
import { unpack } from "../scripts/npm-registry.ts";
import { pnpmEnv } from "../scripts/pnpm-env.ts";
import { readUstar } from "../scripts/ustar.ts";
import { engines, type Engine } from "./engines.ts";
import { startBrowser } from "./start-browser.ts";

const run = promisify(execFile);
const explorer = fileURLToPath(new URL("..", import.meta.url));
const rootLicence = fileURLToPath(new URL("../../LICENSE", import.meta.url));
// The fixture bundle the engine ships, read from the checkout as data.
const fixtures = fileURLToPath(
  new URL("../../internal/host/assets/contract/fixture", import.meta.url),
);

const contractModules = [
  "common.gen",
  "document-changelog.gen",
  "document-grid.gen",
  "document-holds.gen",
  "document-plan.gen",
  "document-proposal.gen",
  "document-rendering-manifest.gen",
  "document-rules.gen",
  "document-sarif.gen",
  "document-tags.gen",
  "documents",
  "entity-binding.gen",
  "entity-changelog-entry.gen",
  "entity-checker-code.gen",
  "entity-decision.gen",
  "entity-exclusion.gen",
  "entity-finding.gen",
  "entity-health.gen",
  "entity-history-entry.gen",
  "entity-plan.gen",
  "entity-preset.gen",
  "entity-proof-result.gen",
  "entity-proposal.gen",
  "entity-release.gen",
  "entity-rendering-manifest.gen",
  "entity-rule-map.gen",
  "entity-rule.gen",
  "entity-rulebook.gen",
  "entity-source.gen",
  "entity-structure.gen",
  "entity-term.gen",
  "entity-tested-set.gen",
  "entity-translation.gen",
  "entity-upstream-set.gen",
  "explorer-reads.gen",
  "fields",
  "ids",
  "index",
  "main",
  "parse",
  "unions",
  "version.gen",
];

// lists is every file each package's archive holds.
const lists = {
  contract: [
    "LICENSE",
    "README.md",
    "package.json",
    ...contractModules.flatMap((name) => [
      `dist/${name}.d.ts`,
      `dist/${name}.js`,
    ]),
  ],
  element: [
    "LICENSE",
    "README.md",
    "package.json",
    "dist/NOTICES.md",
    "dist/index.js",
    "dist/types/element/src/compose.d.ts",
    "dist/types/element/src/define.d.ts",
    "dist/types/element/src/env.d.ts",
    "dist/types/element/src/explorer.d.ts",
    "dist/types/element/src/folder.d.ts",
    "dist/types/element/src/hosted.d.ts",
    "dist/types/element/src/index.d.ts",
    "dist/types/element/src/location.d.ts",
    "dist/types/element/src/notices.container.d.ts",
    "dist/types/element/src/view-ids.d.ts",
  ],
  "plugin-docs": [
    "LICENSE",
    "README.md",
    "package.json",
    "dist/index.js",
    "dist/types/plugin-docs/src/docs-explorer.d.ts",
    "dist/types/plugin-docs/src/index.d.ts",
  ],
  "plugin-portal": [
    "LICENSE",
    "README.md",
    "package.json",
    "dist/index.js",
    "dist/types/plugin-portal/src/index.d.ts",
    "dist/types/plugin-portal/src/portal-explorer.d.ts",
  ],
};
type Package = keyof typeof lists;
const names: Package[] = [
  "contract",
  "element",
  "plugin-docs",
  "plugin-portal",
];

// offList says how an archive's files and its list differ, each file by name.
function offList(files: Iterable<string>, list: readonly string[]): string[] {
  const held = new Set(files);
  return [
    ...[...held]
      .filter((file) => !list.includes(file))
      .map((file) => `${file} is packed and is not on the list`),
    ...list
      .filter((file) => !held.has(file))
      .map((file) => `${file} is on the list and is not packed`),
  ];
}

const ManifestSchema = z.object({
  private: z.boolean().optional(),
  version: z.string(),
  license: z.string().optional(),
  repository: z.unknown(),
  exports: z
    .record(
      z.string(),
      z.union([z.string(), z.object({ default: z.string() })]),
    )
    .optional(),
  dependencies: z.record(z.string(), z.string()).optional(),
  peerDependencies: z.record(z.string(), z.string()).optional(),
  peerDependenciesMeta: z
    .record(z.string(), z.object({ optional: z.boolean() }))
    .optional(),
});

let scratch = "";
let workspace = "";
const archives = new Map<Package, Map<string, Buffer>>();

// linkModules gives the copy the installed packages of one node_modules, a link
// for each, in a folder of the copy's own, since vite writes there. A package of
// this workspace is linked to its copy. The tools and the package manager's own
// records are copied: a write through a link would change the real install.
function linkModules(from: string, to: string): void {
  mkdirSync(to);
  for (const entry of readdirSync(from)) {
    if (entry.startsWith(".vite")) continue;
    if (entry.startsWith(".") && entry !== ".pnpm") {
      cpSync(join(from, entry), join(to, entry), { recursive: true });
      continue;
    }
    if (entry !== "@gragas") {
      symlinkSync(join(from, entry), join(to, entry), "junction");
      continue;
    }
    mkdirSync(join(to, entry));
    for (const name of readdirSync(join(from, entry))) {
      symlinkSync(
        join(workspace, "packages", name),
        join(to, entry, name),
        "junction",
      );
    }
  }
}

// needed is what the packages' builds and pnpm read of the workspace, and all
// that the copy holds: a file someone keeps in the checkout is not copied.
const needed = [
  "build-target.ts",
  "package.json",
  "packages",
  "pnpm-lock.yaml",
  "pnpm-workspace.yaml",
  "scripts",
  "tsconfig.base.json",
  "tsconfig.bundler.json",
  "tsconfig.library.json",
];

function copyWorkspace(): void {
  mkdirSync(workspace);
  const made = ["node_modules", "dist", "dist-embed"];
  for (const entry of needed) {
    cpSync(join(explorer, entry), join(workspace, entry), {
      recursive: true,
      filter: (path) => !made.includes(basename(path)),
    });
  }
  cpSync(rootLicence, join(scratch, "LICENSE"));
  linkModules(join(explorer, "node_modules"), join(workspace, "node_modules"));
  for (const name of readdirSync(join(explorer, "packages"))) {
    linkModules(
      join(explorer, "packages", name, "node_modules"),
      join(workspace, "packages", name, "node_modules"),
    );
  }
}

async function pnpm(name: Package, args: string[]): Promise<void> {
  await run("pnpm", args, {
    cwd: join(workspace, "packages", name),
    env: {
      ...pnpmEnv(explorer),
      pnpm_config_offline: "true",
      // Else pnpm may install before it runs a script, through the links.
      pnpm_config_verify_deps_before_run: "false",
      // The test runner sets NODE_ENV=test, under which vite builds React's
      // development JSX: a user's production build of that archive fails at
      // its first render. The release's build has no NODE_ENV.
      NODE_ENV: "production",
    },
  });
}

// pack is the files of the package's archive as pnpm packs it now, by their
// paths in the package.
async function pack(name: Package): Promise<Map<string, Buffer>> {
  const out = mkdtempSync(join(scratch, "archive-"));
  await pnpm(name, ["pack", "--pack-destination", out]);
  const made = readdirSync(out);
  const { version } = ManifestSchema.parse(
    JSON.parse(
      readFileSync(join(workspace, "packages", name, "package.json"), "utf8"),
    ),
  );
  expect(made).toEqual([`gragas-${name}-${version}.tgz`]);
  const files = readUstar(readFileSync(join(out, made.join(""))));
  return new Map(
    [...files].map(([path, data]) => [path.replace(/^package\//, ""), data]),
  );
}

function archive(name: Package): Map<string, Buffer> {
  const files = archives.get(name);
  if (files === undefined) throw new Error(`${name} was not packed`);
  return files;
}

function manifestOf(name: Package): z.infer<typeof ManifestSchema> {
  const text = archive(name).get("package.json")?.toString("utf8") ?? "";
  return ManifestSchema.parse(JSON.parse(text));
}

// inlined is each library whose code the package's modules hold, as name and
// version: the build marks each module it inlines with a comment that names the
// module's folder in pnpm's store.
function inlined(name: Package): string[] {
  const found = new Set<string>();
  for (const [path, data] of archive(name)) {
    if (!path.endsWith(".js")) continue;
    for (const [, library = "", version = ""] of data
      .toString("utf8")
      .matchAll(/\.pnpm[\\/]((?:@[^+\\/]+\+)?[^@\\/]+)@([^_(\\/]+)/g))
      found.add(`${library.replace("+", "/")} - ${version}`);
  }
  return [...found].sort();
}

// install lays out a project that has installed the packed packages: each
// archive unpacked under node_modules, and beside them the libraries their
// manifests declare, the optional ones too.
function install(): string {
  const project = mkdtempSync(join(scratch, "consumer-"));
  const modules = join(project, "node_modules");
  writeFileSync(
    join(project, "package.json"),
    JSON.stringify({ type: "module" }),
  );
  for (const name of names) {
    for (const [path, data] of archive(name)) {
      const at = join(modules, "@gragas", name, path);
      mkdirSync(dirname(at), { recursive: true });
      writeFileSync(at, data);
    }
    const { dependencies, peerDependencies } = manifestOf(name);
    for (const library of Object.keys({
      ...dependencies,
      ...peerDependencies,
    })) {
      const at = join(modules, library);
      if (library.startsWith("@gragas/") || existsSync(at)) continue;
      mkdirSync(dirname(at), { recursive: true });
      symlinkSync(
        join(explorer, "packages", name, "node_modules", library),
        at,
        "junction",
      );
    }
  }
  return project;
}

// typecheck is what the compiler says of one file of the project that imports
// the package, its declarations checked too, under nodenext.
function typecheck(project: string, name: Package): string[] {
  const file = join(project, `${name}.ts`);
  writeFileSync(
    file,
    `import * as all from "@gragas/${name}";\nexport default all;\n`,
  );
  const program = ts.createProgram([file], {
    module: ts.ModuleKind.NodeNext,
    moduleResolution: ts.ModuleResolutionKind.NodeNext,
    target: ts.ScriptTarget.ES2023,
    lib: ["lib.es2023.d.ts", "lib.dom.d.ts", "lib.dom.iterable.d.ts"],
    types: [],
    strict: true,
    skipLibCheck: false,
    noEmit: true,
  });
  return ts
    .getPreEmitDiagnostics(program)
    .map(
      (d) =>
        `${basename(d.file?.fileName ?? "")}: ${ts.flattenDiagnosticMessageText(d.messageText, " ")}`,
    );
}

// tools is what the workspace's .bin folders hold, by file.
function tools(): Record<string, string> {
  const folders = [
    explorer,
    ...readdirSync(join(explorer, "packages")).map((name) =>
      join(explorer, "packages", name),
    ),
  ].map((root) => join(root, "node_modules", ".bin"));
  return Object.fromEntries(
    folders
      .filter((folder) => existsSync(folder))
      .flatMap((folder) =>
        readdirSync(folder).map((file) => [
          join(folder, file),
          readFileSync(join(folder, file), "utf8"),
        ]),
      ),
  );
}
let before: Record<string, string> = {};

beforeAll(async () => {
  before = tools();
  scratch = mkdtempSync(join(realpathSync(tmpdir()), "gragas-packed-"));
  workspace = join(scratch, "explorer");
  copyWorkspace();
  await Promise.all(names.map((name) => pnpm(name, ["run", "build"])));
  for (const name of names) archives.set(name, await pack(name));
}, 300_000);

afterAll(() => {
  rmSync(scratch, { recursive: true, force: true });
});

describe("packing", () => {
  it("leaves the workspace's tools as they were", () => {
    expect(Object.keys(before).length).toBeGreaterThan(0);
    expect(tools()).toEqual(before);
  });
});

describe.each(names)("the packed %s", (name) => {
  it("holds the files on its list and no other", () => {
    expect(offList(archive(name).keys(), lists[name])).toEqual([]);
  });

  it("names the repository it is published from, stays private and leaves no workspace range", () => {
    const manifest = manifestOf(name);
    // npm holds this to the publishing repository letter for letter.
    expect(manifest.repository).toEqual({
      type: "git",
      url: "git+https://github.com/birdtable/gragas.git",
      directory: `explorer/packages/${name}`,
    });
    expect(manifest.private).toBe(true);
    expect(manifest.license).toBe("Apache-2.0");
    expect(Object.values(manifest.dependencies ?? {})).not.toContainEqual(
      expect.stringContaining("workspace:"),
    );
  });
});

describe("what the packed packages owe others", () => {
  it.each(names)("%s holds the repository's licence, byte for byte", (name) => {
    expect(archive(name).get("LICENSE")?.toString("utf8")).toBe(
      readFileSync(rootLicence, "utf8"),
    );
  });

  // supply.licences.6. A package that comes to inline a library turns this red
  // until its build writes the notices and its list names them.
  it("is a notice, with its text, for each library a package inlines", () => {
    const missing = names.flatMap((name) => {
      const notices = archive(name).get("dist/NOTICES.md")?.toString("utf8");
      const sections = (notices ?? "").split(/^## /m);
      return inlined(name)
        .filter(
          (library) =>
            !sections.some(
              (section) =>
                section.startsWith(`${library} (`) &&
                section.includes("Copyright"),
            ),
        )
        .map((library) => `${name}: ${library}`);
    });
    expect(missing).toEqual([]);
    expect(names.filter((name) => inlined(name).length > 0)).toEqual([
      "element",
    ]);
  });

  it("is no font's licence, since the element inlines no font", () => {
    const code = archive("element").get("dist/index.js")?.toString("utf8");
    expect(code).not.toMatch(/@font-face|data:font/);
  });

  it("is React's types as an optional peer where declarations import them", () => {
    const importing = names.filter((name) =>
      [...archive(name)].some(
        ([path, data]) =>
          path.endsWith(".d.ts") &&
          data.toString("utf8").includes('from "react"'),
      ),
    );
    expect(importing).toEqual(["element", "plugin-docs", "plugin-portal"]);
    for (const name of importing) {
      const manifest = manifestOf(name);
      expect(manifest.peerDependencies?.["@types/react"]).toBe("^19");
      expect(manifest.peerDependenciesMeta?.["@types/react"]).toEqual({
        optional: true,
      });
    }
  });
});

// keepBuilds makes the build of each package but the element do nothing in the
// copy, and returns what puts the manifests back. The set-up has built all four
// by the same script, and building them again took most of the dry run's time.
// The element is built again: the pack step's own production build is asserted.
function keepBuilds(): () => void {
  const ScriptsSchema = z.looseObject({
    scripts: z.record(z.string(), z.string()),
  });
  const held = names
    .filter((name) => name !== "element")
    .map((name) => {
      const path = join(workspace, "packages", name, "package.json");
      const text = readFileSync(path, "utf8");
      const manifest = ScriptsSchema.parse(JSON.parse(text));
      manifest.scripts["build"] = "node -e 0";
      writeFileSync(path, JSON.stringify(manifest));
      return { path, text };
    });
  return () => {
    for (const { path, text } of held) writeFileSync(path, text);
  };
}

// stepLine is what a script of the release prints as a step of it ends.
const stepLine = /built in|prepack|\.tgz$|nothing is published/;

// timed runs a script of the release and writes the line of each step with the
// time since its start, so a slow run's log says which step took the time.
async function timed(args: string[], env?: NodeJS.ProcessEnv): Promise<string> {
  const start = performance.now();
  const say = (line: string): void => {
    const ms = Math.round(performance.now() - start);
    process.stdout.write(`${String(ms)} ms: ${line}\n`);
  };
  const running = run(process.execPath, args, { env });
  running.child.stdout?.on("data", (data: Buffer | string) => {
    for (const line of data.toString().split("\n"))
      if (stepLine.test(line.trim())) say(line);
  });
  const { stdout } = await running;
  say(`${basename(args[0] ?? "")} ended`);
  return stdout;
}

// The release's own two steps, as its workflow runs them, in the copy. While all
// four are private the publish step publishes nothing, so no registry is asked.
describe("a dry run of the release over the packed archives", () => {
  it("packs the four at a tag and publishes none while they are private", async () => {
    const book = join("internal", "model", "book.go");
    mkdirSync(join(scratch, "internal", "model"), { recursive: true });
    cpSync(join(explorer, "..", book), join(scratch, book));
    const out = join(scratch, "release");
    const env = {
      ...pnpmEnv(explorer),
      pnpm_config_offline: "true",
      pnpm_config_verify_deps_before_run: "false",
    };
    const script = (name: string): string => join(workspace, "scripts", name);
    // Nothing listens here, so no run of this test asks the public registry.
    const nowhere = ["--registry", "http://127.0.0.1:9"];
    const restore = keepBuilds();
    try {
      await timed(
        [script("npm-pack.ts"), "--tag", "v1.2.3", "--out", out, ...nowhere],
        env,
      );
    } finally {
      restore();
    }
    expect(readdirSync(out).sort()).toEqual([
      `gragas-contract-${CURRENT_MAJOR}.${CURRENT_MINOR}.0.tgz`,
      "gragas-element-1.2.3.tgz",
      "gragas-plugin-docs-1.2.3.tgz",
      "gragas-plugin-portal-1.2.3.tgz",
    ]);
    // The release's archive holds the files the lists above name, no other.
    const staged = unpack(readFileSync(join(out, "gragas-element-1.2.3.tgz")));
    expect(offList(staged.keys(), lists.element)).toEqual([]);
    // This run's NODE_ENV is test: the release's pack is a production build
    // all the same, with none of React's development JSX.
    expect(staged.get("dist/index.js")?.toString("utf8")).not.toContain(
      "jsxDEV",
    );
    const said = await timed([
      script("npm-publish.ts"),
      "--in",
      out,
      "--dry-run",
      ...nowhere,
    ]);
    expect(said).toContain("nothing is published");
  });
});

describe("a planted file", () => {
  it("is refused by name, and so is a listed file that is gone", async () => {
    const dir = join(workspace, "packages", "plugin-docs");
    writeFileSync(join(dir, "dist", "planted.txt"), "planted\n");
    rmSync(join(dir, "dist", "index.js"));
    const files = await pack("plugin-docs");
    expect(offList(files.keys(), lists["plugin-docs"])).toEqual([
      "dist/planted.txt is packed and is not on the list",
      "dist/index.js is on the list and is not packed",
    ]);
  });
});

describe("a project that installed the packed packages", () => {
  it.each(names)("typechecks a file that imports %s under nodenext", (name) => {
    expect(typecheck(install(), name)).toEqual([]);
  });

  it("is told of a declaration the archive lacks", () => {
    const project = install();
    rmSync(
      join(
        project,
        "node_modules/@gragas/element/dist/types/element/src/define.d.ts",
      ),
    );
    expect(typecheck(project, "element").join("\n")).toContain("./define.ts");
  });
});

// runIn is what a script of the installed project prints: plain Node, which
// finds the packages by their names, with no condition and no alias.
async function runIn(
  project: string,
  script: string,
  args: string[],
): Promise<unknown> {
  const { stdout } = await run(process.execPath, [script, ...args], {
    cwd: project,
    env: { PATH: process.env["PATH"], NODE_ENV: "production" },
  });
  return JSON.parse(stdout);
}

// Each document of a folder, read by the packed contract's schema of its name:
// rendering-manifest.json by RenderingManifestDocument.
const parser = `import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import * as contract from "@gragas/contract";
const folder = process.argv[2];
const read = readdirSync(folder)
  .filter((file) => file.endsWith(".json"))
  .sort()
  .map((file) => {
    const name = file.slice(0, -5).replace(/(?:^|-)(.)/g, (_, c) => c.toUpperCase()) + "Document";
    if (contract[name] === undefined) return [file, "no " + name];
    const document = JSON.parse(readFileSync(join(folder, file), "utf8"));
    return [file, contract.parse(contract[name], document).status];
  });
process.stdout.write(JSON.stringify(read));
`;

function parseFixtures(project: string): Promise<unknown> {
  writeFileSync(join(project, "parse.mjs"), parser);
  return runIn(project, "parse.mjs", [fixtures]);
}

// entriesOf is every entry the packed manifests export, by the name a user
// imports it by.
function entriesOf(name: Package): string[] {
  return Object.keys(manifestOf(name).exports ?? {}).map(
    (key) => `@gragas/${name}${key.slice(1)}`,
  );
}

// atImport is what import-entry.ts records as the project imports the entry.
function atImport(project: string, entry: string): Promise<unknown> {
  const file = join(project, "entry.mjs");
  writeFileSync(file, `import ${JSON.stringify(entry)};\n`);
  return runIn(project, join(explorer, "test", "import-entry.ts"), [file]);
}

// The fixture release's rows, which the element reads from where `src` says.
const rows = join(explorer, "packages/core/test/fixtures/rows.json");

const page = `<!doctype html>
<meta charset="utf-8">
<title>a plain page</title>
<body>
<script type="module" src="./main.js"></script>
`;
const main = `import { define } from "@gragas/element";
define();
const element = document.createElement("gragas-explorer");
element.setAttribute("src", "/data/");
element.setAttribute("view", "rules");
document.body.append(element);
`;

// bundle builds the project's page as a user's bundler does: vite, with no
// config file, so nothing but the installed packages answers an import.
async function bundle(project: string): Promise<string> {
  writeFileSync(join(project, "index.html"), page);
  writeFileSync(join(project, "main.js"), main);
  const vite = join(explorer, "packages/element/node_modules/vite/bin/vite.js");
  const env = { ...process.env };
  delete env["NODE_ENV"];
  await run(process.execPath, [vite, "build"], { cwd: project, env });
  return join(project, "dist");
}

const types: Record<string, string> = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".json": "application/json",
};

// opened is what the engine finds on the built page: whether the element is
// registered, whether it drew its view of the fixture rulebook, and what the
// page threw.
async function opened(
  built: string,
  engine: Engine,
): Promise<{ registered: boolean; drawn: boolean; errors: string[] }> {
  const server = createServer((request, response) => {
    const { pathname } = new URL(request.url ?? "/", "http://localhost");
    const file =
      pathname === "/data/rows.json"
        ? rows
        : join(built, pathname === "/" ? "index.html" : pathname);
    if (!existsSync(file)) {
      response.writeHead(404).end();
      return;
    }
    response.setHeader("Content-Type", types[extname(file)] ?? "text/plain");
    response.end(readFileSync(file));
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const browser = await startBrowser({ chromium, webkit }[engine]);
  try {
    const address = server.address();
    if (address === null || typeof address === "string")
      throw new Error("the server has no port");
    const tab = await browser.newPage();
    const errors: string[] = [];
    tab.on("pageerror", (error) => errors.push(error.message));
    // The load event comes after the page's module has run, or failed.
    await tab.goto(`http://127.0.0.1:${String(address.port)}/`);
    const registered = await tab.evaluate(
      () => customElements.get("gragas-explorer") !== undefined,
    );
    if (!registered) return { registered, drawn: false, errors };
    const view = tab.locator(
      'gragas-explorer [data-part="rules-view"][data-state="ready"]',
    );
    // A view that never comes is reported with what the page threw.
    await view.waitFor({ timeout: 10_000 }).catch(() => undefined);
    return { registered, drawn: (await view.count()) === 1, errors };
  } finally {
    await browser.close();
    server.close();
  }
}

describe("the packed contract in an installed project", () => {
  it("parses every document of the fixture bundle", async () => {
    const documents = readdirSync(fixtures)
      .filter((file) => file.endsWith(".json"))
      .sort();
    expect(documents.length).toBeGreaterThan(0);
    expect(await parseFixtures(install())).toEqual(
      documents.map((file) => [file, "ok"]),
    );
  });

  it("fails where the archive lacks a file", async () => {
    const project = install();
    rmSync(join(project, "node_modules/@gragas/contract/dist/parse.js"));
    await expect(parseFixtures(project)).rejects.toThrow(/parse\.js/);
  });
});

describe("an entry of the packed packages", () => {
  it("does nothing as an installed project imports it", async () => {
    const project = install();
    const found: Record<string, unknown> = {};
    for (const name of names) {
      expect(entriesOf(name).length).toBeGreaterThan(0);
      for (const entry of entriesOf(name)) {
        found[entry] = await atImport(project, entry);
      }
    }
    const nothing = { found: [], styles: [] };
    expect(found).toEqual(
      Object.fromEntries(Object.keys(found).map((entry) => [entry, nothing])),
    );
  });

  it("is told of where it reads the environment as it loads", async () => {
    const project = install();
    appendFileSync(
      join(project, "node_modules/@gragas/plugin-docs/dist/index.js"),
      "\nprocess.env.HOME;\n",
    );
    expect(await atImport(project, "@gragas/plugin-docs")).toEqual({
      found: ["environment read: HOME"],
      styles: [],
    });
  });
});

describe("the packed element in a plain page", () => {
  it.each(engines)(
    "registers through its define() and draws, in %s",
    async (engine) => {
      expect(await opened(await bundle(install()), engine)).toEqual({
        registered: true,
        drawn: true,
        errors: [],
      });
    },
  );

  it.each(engines)(
    "is seen not to register where define() registers nothing, in %s",
    async (engine) => {
      const project = install();
      const file = join(project, "node_modules/@gragas/element/dist/index.js");
      const code = readFileSync(file, "utf8");
      expect(code).toContain("customElements.define(");
      writeFileSync(
        file,
        code.replace("customElements.define(", "(() => undefined)("),
      );
      expect(await opened(await bundle(project), engine)).toEqual({
        registered: false,
        drawn: false,
        errors: [],
      });
    },
  );
});
