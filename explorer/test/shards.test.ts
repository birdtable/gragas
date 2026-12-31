// CI runs the explorer's tests as four shards of one vitest run (ci-explorer-test-a, -b, -c and -d),
// and the landing as two. What that rests on is held here on a made-up workspace: the shards are every test file, each in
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

describe.each([2, 4])("%i shards", { timeout: 60_000 }, (count) => {
  const all = (): ReturnType<typeof shard>[] =>
    Array.from({ length: count }, (_, i) =>
      shard(`${String(i + 1)}/${String(count)}`),
    );

  it("are every test file, each in one", () => {
    for (const file of files(5)) {
      writeFileSync(join(root, file), 'test("made up", () => {});\n');
    }
    const parts = all();
    expect(parts.filter((p) => p.status !== 0)).toEqual([]);
    expect(parts.flatMap((p) => p.ran).sort()).toEqual(files(5));
  });

  it("plant: a shard that has no test ends red", () => {
    writeFileSync(join(root, "made-up-0.test.mjs"), 'test("x", () => {});\n');
    const statuses = all().map((p) => p.status);
    expect(statuses.filter((s) => s !== 0).length).toBeGreaterThan(0);
  });
});
