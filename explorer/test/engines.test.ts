// The engine switch (test/engines.ts) and the per-engine scripts CI's jobs call
// by name: the Chromium job where a change lands and the nightly WebKit job each
// run `pnpm run test:<engine>`, so a renamed script or one that runs the other
// engine would leave a job running nothing it means to. Risk: a misspelt
// GRAGAS_BROWSER_ENGINES that runs no engine, or one alone, and passes.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { enginesFrom, known, project } from "./engines.ts";

const root = fileURLToPath(new URL("..", import.meta.url));

describe("the browser engines", () => {
  it("are both when GRAGAS_BROWSER_ENGINES is unset", () => {
    expect(enginesFrom(undefined)).toEqual([...known]);
  });

  it("are those a comma list names, once each, in its order", () => {
    expect(enginesFrom("chromium")).toEqual(["chromium"]);
    expect(enginesFrom("webkit, chromium,webkit")).toEqual([
      "webkit",
      "chromium",
    ]);
  });

  it.each(["firefox", "Chromium", "chromium,safari", "", ","])(
    "refuse %j, naming it",
    (value) => {
      expect(() => enginesFrom(value)).toThrow(
        `GRAGAS_BROWSER_ENGINES=${JSON.stringify(value)}`,
      );
    },
  );
});

describe("the per-engine scripts", () => {
  const { scripts } = z
    .object({ scripts: z.record(z.string(), z.string()) })
    .parse(JSON.parse(readFileSync(`${root}/package.json`, "utf8")));

  it.each(known)(
    "test:%s builds the contract, then runs that engine alone",
    (engine) => {
      const script = scripts[`test:${engine}`];
      expect(script, `package.json has no test:${engine}`).toBeDefined();
      expect(script).toMatch(/^node scripts\/ensure-contract\.ts -- .* && /);
      expect(script).toMatch(
        new RegExp(`&& node scripts/engine-test\\.ts ${engine}$`),
      );
    },
  );

  it("names each engine's vitest project, for each browser project", () => {
    expect(known.map((e) => project("browser", e))).toEqual([
      "browser-chromium",
      "browser-webkit",
    ]);
    expect(known.map((e) => project("plugins", e))).toEqual([
      "plugins-chromium",
      "plugins-webkit",
    ]);
  });

  it.each([
    [[]],
    [["firefox"]],
    [["chromium,webkit"]],
    [["chromium", "webkit"]],
  ])("engine-test refuses %j before it runs anything", (args) => {
    const r = spawnSync(process.execPath, ["scripts/engine-test.ts", ...args], {
      cwd: root,
      encoding: "utf8",
    });
    expect(r.status, `${r.stdout}${r.stderr}`).not.toBe(0);
    expect(r.stderr).toMatch(/^engine-test\.ts: /m);
    expect(r.stdout).not.toMatch(/vitest run/);
  });
});
