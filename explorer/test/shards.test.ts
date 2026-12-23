// CI runs the explorer's tests as two shards of one vitest run (ci-explorer-test-a and -b). What
// that rests on is held here on a made-up workspace: the two shards are every test file, each in
// one, and a shard with no file ends red.
import { spawnSync } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

const vitest = fileURLToPath(
  new URL("../node_modules/vitest/vitest.mjs", import.meta.url),
);

let root: string;
beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "gragas-shards-"));
});
afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

const files = (n: number): string[] =>
  Array.from({ length: n }, (_, i) => `made-up-${String(i)}.test.mjs`);

function shard(at: string): { status: number | null; ran: string[] } {
  const done = spawnSync(
    process.execPath,
    [
      vitest,
      "run",
      "--root",
      root,
      "--globals",
      "--reporter=verbose",
      `--shard=${at}`,
    ],
    { cwd: root, encoding: "utf8", env: { ...process.env, NO_COLOR: "1" } },
  );
  const ran = new Set(done.stdout.match(/made-up-\d+\.test\.mjs/g));
  return { status: done.status, ran: [...ran] };
}

describe("two shards", { timeout: 60_000 }, () => {
  it("are every test file, each in one", () => {
    for (const file of files(5)) {
      writeFileSync(join(root, file), 'test("made up", () => {});\n');
    }
    const [first, second] = [shard("1/2"), shard("2/2")];
    expect([first.status, second.status]).toEqual([0, 0]);
    expect([...first.ran, ...second.ran].sort()).toEqual(files(5));
  });

  it("plant: a shard that has no test ends red", () => {
    writeFileSync(join(root, "made-up-0.test.mjs"), 'test("x", () => {});\n');
    const statuses = [shard("1/2").status, shard("2/2").status];
    expect(statuses.filter((s) => s !== 0).length).toBeGreaterThan(0);
  });
});
