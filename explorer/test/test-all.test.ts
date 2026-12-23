// scripts/test-all.ts runs every package's tests and then the workspace's own vitest run, all of
// them whatever the one before did, and ends red if any was red, with a last line naming the red
// ones. It is checked on a made-up workspace under the temp folder: three packages, one of which
// depends on the first, run by the pinned pnpm, and a stand-in for the workspace's vitest that
// prints its arguments and ends as planted.
import { spawn } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

const script = fileURLToPath(
  new URL("../scripts/test-all.ts", import.meta.url),
);

let root = "";
beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "test-all-"));
});
afterEach(() => {
  rmSync(root, { recursive: true, force: true, maxRetries: 5 });
});

// plant writes the workspace: a package's tests end with its number, the workspace's vitest run
// with `workspace`. b depends on a.
function plant(
  packages: { a: number; b: number; c: number },
  workspace: number,
): void {
  writeFileSync(
    join(root, "pnpm-workspace.yaml"),
    "packages:\n  - packages/*\n",
  );
  writeFileSync(
    join(root, "package.json"),
    JSON.stringify({ name: "made-up", private: true }),
  );
  for (const [name, code] of Object.entries(packages)) {
    const dir = join(root, "packages", name);
    mkdirSync(dir, { recursive: true });
    writeFileSync(
      join(dir, "package.json"),
      JSON.stringify({
        name,
        version: "1.0.0",
        dependencies: name === "b" ? { a: "workspace:*" } : {},
        scripts: { test: "node t.mjs" },
      }),
    );
    writeFileSync(
      join(dir, "t.mjs"),
      `console.log("ran ${name}");\nprocess.exitCode = ${String(code)};\n`,
    );
  }
  const vitest = join(root, "node_modules", "vitest");
  mkdirSync(vitest, { recursive: true });
  writeFileSync(
    join(vitest, "vitest.mjs"),
    `import { writeFileSync } from "node:fs";\nwriteFileSync("vitest-ran", "");\nconsole.log("ran the workspace's: " + process.argv.slice(2).join(" "));\nprocess.exitCode = ${String(workspace)};\n`,
  );
}

interface Done {
  status: number | null;
  signal: NodeJS.Signals | null;
  stdout: string;
  last: string;
}

// testAll runs the script in the made-up workspace; after `running` is printed, stop ends it.
function testAll(args: string[], stopAt?: string): Promise<Done> {
  return new Promise((done, fail) => {
    const child = spawn(process.execPath, [script, ...args], {
      cwd: root,
      env: { ...process.env, pnpm_config_verify_deps_before_run: "false" },
    });
    let stdout = "";
    let stderr = "";
    child.stdout.on("data", (chunk) => {
      stdout += String(chunk);
      if (stopAt !== undefined && stdout.includes(stopAt))
        child.kill("SIGTERM");
    });
    child.stderr.on("data", (chunk) => {
      stderr += String(chunk);
    });
    child.on("error", fail);
    child.on("close", (status, signal) => {
      const last = stderr.trimEnd().split("\n").at(-1) ?? "";
      done({ status, signal, stdout, last });
    });
  });
}

describe("test-all", { timeout: 60_000 }, () => {
  it("shows a red early package and a red workspace run, and runs what depends on the red one", async () => {
    plant({ a: 1, b: 0, c: 0 }, 1);
    const done = await testAll([]);
    expect(done.status).toBe(1);
    for (const ran of ["ran a", "ran b", "ran c", "ran the workspace's"]) {
      expect(done.stdout).toContain(ran);
    }
    expect(done.last).toBe(
      "test-all: red: packages/a, the workspace's own vitest run",
    );
  });

  it("ends red on one red package alone", async () => {
    plant({ a: 0, b: 0, c: 1 }, 0);
    const done = await testAll([]);
    expect(done.status).toBe(1);
    expect(done.last).toBe("test-all: red: packages/c");
  });

  it("names every red package", async () => {
    plant({ a: 1, b: 1, c: 0 }, 0);
    const done = await testAll([]);
    expect(done.status).toBe(1);
    expect(done.last).toBe("test-all: red: packages/a, packages/b");
  });

  it("ends red on the workspace's run alone", async () => {
    plant({ a: 0, b: 0, c: 0 }, 1);
    const done = await testAll([]);
    expect(done.status).toBe(1);
    expect(done.last).toBe("test-all: red: the workspace's own vitest run");
  });

  it("ends green, the arguments reaching the workspace's vitest run", async () => {
    plant({ a: 0, b: 0, c: 0 }, 0);
    const done = await testAll(["--project", "node", "--shard=1/2"]);
    expect(done.status).toBe(0);
    expect(done.stdout).toContain(
      "ran the workspace's: run --project node --shard=1/2",
    );
  });

  it("leaves the packages' tests to the last shard", async () => {
    plant({ a: 1, b: 0, c: 0 }, 0);
    for (const at of ["1/3", "2/3"]) {
      const earlier = await testAll([`--shard=${at}`]);
      expect(earlier.status).toBe(0);
      expect(earlier.stdout).not.toContain("ran a");
      expect(earlier.stdout).toContain(
        `ran the workspace's: run --shard=${at}`,
      );
    }
    const last = await testAll(["--shard=3/3"]);
    expect(last.last).toBe("test-all: red: packages/a");
  });

  it("is ended by a stop signal, with no workspace run after it", async () => {
    plant({ a: 0, b: 0, c: 0 }, 0);
    writeFileSync(
      join(root, "packages", "a", "t.mjs"),
      'console.log("sleeping");\nsetTimeout(() => {}, 3000);\n',
    );
    const done = await testAll([], "sleeping");
    expect(done.signal).toBe("SIGTERM");
    expect(existsSync(join(root, "vitest-ran"))).toBe(false);
  });
});
