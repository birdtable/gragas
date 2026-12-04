// The engine switch (test/engines.ts) and the per-engine scripts CI's jobs call
// by name: the Chromium job where a change lands and the nightly WebKit job each
// run `pnpm run test:<engine>`, so a renamed script or one that runs the other
// engine would leave a job running nothing it means to.
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { enginesFrom, known, project } from "./engines.ts";

const root = fileURLToPath(new URL("..", import.meta.url));

describe("enginesFrom", () => {
  it("keeps both engines when the variable is unset", () => {
    expect(enginesFrom(undefined)).toEqual(["chromium", "webkit"]);
  });

  it("keeps the engines a list names, once each, in its order", () => {
    expect(enginesFrom("chromium")).toEqual(["chromium"]);
    expect(enginesFrom(" webkit , chromium,webkit")).toEqual([
      "webkit",
      "chromium",
    ]);
  });

  it("ends the run on a name that is not an engine, or an empty list", () => {
    expect(() => enginesFrom("firefox")).toThrow(/"firefox" is not one of/);
    expect(() => enginesFrom("")).toThrow(/"" is not one of/);
    expect(() => enginesFrom("chromium,")).toThrow(/"" is not one of/);
  });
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

  it("names each engine's vitest project", () => {
    expect(known.map(project)).toEqual(["browser-chromium", "browser-webkit"]);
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
