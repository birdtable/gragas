// The element's built output, as a host's bundler gets it (S38, ts.compiler.3):
// the vite library build writes one ES module and no stylesheet, inlines no
// CommonJS that requires a library left to the host (it throws in an ES
// module). The build runs in memory from the package's own vite.config.ts.
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build, type Rolldown } from "vite";
import { beforeAll, describe, expect, it, vi } from "vitest";

const root = fileURLToPath(new URL("..", import.meta.url));

// The limit of a step that runs a whole library build, in setup or in the one
// test that needs a build of its own. It is wide because a build takes seconds
// on a slow machine that runs the other packages' tests beside it.
const buildLimit = 30_000;

type Output = Rolldown.OutputChunk | Rolldown.OutputAsset;

async function built(): Promise<Output[]> {
  const result = await build({
    root,
    configFile: join(root, "vite.config.ts"),
    logLevel: "silent",
    build: { write: false },
  });
  const outputs = Array.isArray(result) ? result : [result];
  return outputs.flatMap((o) => ("output" in o ? o.output : []));
}

describe("the element's build", () => {
  // The build as it ships, made once for the tests that only read it.
  let shipped: readonly Output[];

  beforeAll(async () => {
    shipped = await built();
  }, buildLimit);

  it("writes one ES module and no stylesheet", () => {
    expect(shipped.map((o) => o.fileName)).toEqual(["index.js", "NOTICES.md"]);
  });

  it("inlines no CommonJS require of a library left to the host", () => {
    const code = shipped.flatMap((o) => (o.type === "chunk" ? [o.code] : []));
    expect(code.filter((c) => c.includes("Calling `require`"))).toEqual([]);
  });

  // A build of its own: it is made under another setting.
  it(
    "carries the program's version a build is given",
    { timeout: buildLimit },
    async () => {
      vi.stubEnv("VITE_GRAGAS_VERSION", "v9.8.7-planted");
      try {
        const output = await built();
        const code = output.map((o) => (o.type === "chunk" ? o.code : ""));
        expect(code.join("")).toContain("v9.8.7-planted");
      } finally {
        vi.unstubAllEnvs();
      }
    },
  );
});
