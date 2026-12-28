// The copy the program embeds is the same bytes wherever it is built: the
// workspace's sources are put into two folders, of another name and depth, each
// installs from the lockfile with no network, and each builds the copy. A path
// or a date of the build that reached a file would tell the two apart. The
// builds inherit this run's NODE_ENV, which is "test": a copy that followed it
// would be a development build, with the folder's path at each element.
import { execFile } from "node:child_process";
import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { program } from "../scripts/program.ts";

const run = promisify(execFile);

// pnpm runs the pnpm this run was started with, as the gate scripts do.
function pnpm(
  args: string[],
  options: { cwd: string; env?: NodeJS.ProcessEnv; maxBuffer?: number },
): Promise<{ stdout: string; stderr: string }> {
  return run(...program("pnpm", args), { ...options, encoding: "utf8" });
}
const workspace = fileURLToPath(new URL("..", import.meta.url));

// What an install or a build leaves behind, which is no source.
const left = new Set(["node_modules", "dist", "dist-embed", "dist-folder"]);

// filesUnder is each file below dir, by its path there, with its bytes.
function filesUnder(dir: string): Map<string, Buffer> {
  const entries = readdirSync(dir, { recursive: true, withFileTypes: true });
  return new Map(
    entries
      .filter((e) => e.isFile())
      .map((e) => {
        const path = join(e.parentPath, e.name);
        return [relative(dir, path), readFileSync(path)] as const;
      })
      .sort(([a], [b]) => (a < b ? -1 : 1)),
  );
}

// differing is each path that one tree has and the other has not, or has with
// other bytes.
function differing(
  one: ReadonlyMap<string, Buffer>,
  two: ReadonlyMap<string, Buffer>,
): string[] {
  return [...new Set([...one.keys(), ...two.keys()])]
    .filter((path) => {
      const bytes = two.get(path);
      return bytes === undefined || one.get(path)?.equals(bytes) !== true;
    })
    .sort();
}

let scratch = "";

beforeAll(() => {
  scratch = realpathSync(mkdtempSync(join(tmpdir(), "explorer-folders-")));
});

// The folders hold two installed workspaces, many thousands of files: deleting
// them alone takes more than the default 10 s on a cold machine.
afterAll(() => {
  rmSync(scratch, { recursive: true, force: true });
}, 120_000);

// optionsIn is how a command runs in the folder dir.
function optionsIn(dir: string): {
  cwd: string;
  env: NodeJS.ProcessEnv;
  maxBuffer: number;
} {
  return {
    cwd: dir,
    env: { ...process.env, VITE_GRAGAS_VERSION: "v0.0.0-folders" },
    maxBuffer: 64 * 1024 * 1024,
  };
}

// installInto puts the workspace's sources in the folder dir and installs what
// the copy's builds use.
async function installInto(dir: string): Promise<void> {
  mkdirSync(dir, { recursive: true });
  cpSync(workspace, dir, {
    recursive: true,
    filter: (path) => !left.has(basename(path)),
  });
  const options = optionsIn(dir);
  // The folders may be on another file system than the workspace, where pnpm
  // would take a store of its own: an empty one, with no network to fill it.
  const store = (
    await pnpm(["store", "path"], { cwd: workspace })
  ).stdout.trim();
  await pnpm(
    [
      "install",
      "--frozen-lockfile",
      "--offline",
      `--config.storeDir=${store}`,
      // Only what the copy's builds use.
      "--filter=@gragas/standalone...",
      "--filter=@gragas/element...",
    ],
    options,
  );
}

// buildCopyIn builds the contract and the copy of the workspace installed in
// dir, and returns the copy's files.
async function buildCopyIn(dir: string): Promise<Map<string, Buffer>> {
  const options = optionsIn(dir);
  await pnpm(["--filter", "@gragas/contract", "run", "build"], options);
  const out = join(dir, "copy");
  await run(
    process.execPath,
    [join(dir, "scripts", "explorer-copy.ts"), out, "--", "pnpm"],
    options,
  );
  return filesUnder(out);
}

describe("the explorer's copy", () => {
  it("has the same bytes from two folders", { timeout: 300_000 }, async () => {
    // The two install side by side, each into its own folder from the one
    // store. They build one after the other, so a whole build lies between any
    // write of the first folder and the same write of the second, and a date
    // written to the second tells them apart.
    const first = join(scratch, "one");
    const second = join(scratch, "another", "deeper", "two");
    // Both installs end before either's failure is thrown: the folders are
    // removed next.
    const installed = await Promise.allSettled([
      installInto(first),
      installInto(second),
    ]);
    for (const i of installed) {
      if (i.status === "rejected") {
        throw i.reason;
      }
    }
    const one = await buildCopyIn(first);
    const two = await buildCopyIn(second);
    expect(one.size).toBeGreaterThan(0);
    expect(differing(one, two)).toEqual([]);
  });

  it("names a file that differs, and one that only one folder has", () => {
    const tree = (
      name: string,
      files: Record<string, string>,
    ): Map<string, Buffer> => {
      const dir = join(scratch, name);
      mkdirSync(dir);
      for (const [path, text] of Object.entries(files))
        writeFileSync(join(dir, path), text);
      return filesUnder(dir);
    };
    expect(
      differing(
        tree("plant-one", { "a.js": "/one/a", "b.js": "b", "c.js": "c" }),
        tree("plant-two", { "a.js": "/two/a", "b.js": "b", "d.js": "d" }),
      ),
    ).toEqual(["a.js", "c.js", "d.js"]);
  });
});
