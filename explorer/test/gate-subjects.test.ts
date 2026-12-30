// ts.gates.1: each gate script of scripts/ imports the guard first, never calls
// process.exit, and refuses an empty subject. Each plant here is a subject with
// nothing in it. The notices gate's plant is in licences.test.ts.
import { spawnSync } from "node:child_process";
import {
  cpSync,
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
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { writeCopy } from "../scripts/copy-manifest.ts";
import { found } from "./subject.ts";

const scripts = fileURLToPath(new URL("../scripts/", import.meta.url));
const modules = fileURLToPath(new URL("../node_modules", import.meta.url));

/** The files of scripts/ that a gate imports and nobody runs. */
const libraries = [
  "copy-manifest.ts",
  "folder-paths.ts",
  "gate-guard.ts",
  "npm-registry.ts",
  "npm-stage.ts",
  "pnpm-env.ts",
  "program.ts",
  "ustar.ts",
];

let scratch = "";
beforeAll(() => {
  scratch = mkdtempSync(join(tmpdir(), "gate-subjects-"));
});
afterAll(() => {
  rmSync(scratch, { recursive: true, force: true });
});

function run(
  script: string,
  args: string[],
  env: NodeJS.ProcessEnv = process.env,
): { status: number | null; stderr: string } {
  const done = spawnSync(process.execPath, [script, ...args], {
    encoding: "utf8",
    env,
  });
  return { status: done.status, stderr: done.stderr };
}

const folder = (name: string): string => {
  const at = join(scratch, name);
  mkdirSync(at, { recursive: true });
  return at;
};

describe("the gate scripts", () => {
  const gates = found(
    readdirSync(scripts).filter((f) => !libraries.includes(f)),
    "gate script",
  );

  it.each(gates)("%s imports the guard first and never exits", (name) => {
    const text = readFileSync(join(scripts, name), "utf8");
    expect(/^import .*$/m.exec(text)?.[0]).toBe('import "./gate-guard.ts";');
    expect(text).not.toMatch(/process\.exit\(/);
  });

  it("write-nothing refuses a root with no file", () => {
    const done = run(join(scripts, "write-nothing.ts"), [
      "--root",
      folder("nothing"),
      "--",
      process.execPath,
      "-e",
      "0",
    ]);
    expect(done.status).not.toBe(0);
    expect(done.stderr).toContain("no file under");
  });

  it("ensure-contract refuses a package with no source", () => {
    const pkg = folder("contract");
    folder("contract/dist/fixtures");
    for (const out of [
      "dist/.tsbuildinfo",
      "dist/fixtures/.tsbuildinfo",
      "dist/fixtures/index.js",
    ]) {
      writeFileSync(join(pkg, out), "x\n");
    }
    const done = run(join(scripts, "ensure-contract.ts"), [
      "--package",
      pkg,
      "--",
      process.execPath,
      "-e",
      "0",
    ]);
    expect(done.status).not.toBe(0);
    expect(done.stderr).toContain("no source under");
  });

  it("pack-paths refuses a workspace with no published package", () => {
    const tree = folder("pack");
    cpSync(scripts, join(tree, "scripts"), { recursive: true });
    symlinkSync(modules, join(tree, "node_modules"), "junction");
    folder("pack/packages");
    const done = run(join(tree, "scripts", "pack-paths.ts"), [], {
      ...process.env,
      GITHUB_ACTIONS: "true",
    });
    expect(done.status).not.toBe(0);
    expect(done.stderr).toContain("nothing to pack");
  });

  it("the publish step refuses a folder with no archive", () => {
    const done = run(join(scripts, "npm-publish.ts"), [
      "--in",
      folder("archives"),
      "--dry-run",
    ]);
    expect(done.status).not.toBe(0);
    expect(done.stderr).toContain("holds no archive");
  });

  it("the explorer copy refuses no packaging", () => {
    expect(() => {
      writeCopy(folder("copy"), [], "0.0.0");
    }).toThrow("no packaging");
  });
});

describe("a check's subject", () => {
  it("is refused when nothing was found", () => {
    expect(() => found([], "source")).toThrow("no source found");
    expect(found([1], "source")).toEqual([1]);
  });
});
