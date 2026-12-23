// The element's built output, as a host's bundler gets it (S38, ts.compiler.3):
// the vite library build writes one ES module and no stylesheet, inlines no
// CommonJS that requires a library left to the host (it throws in an ES
// module), and no module of the here view is in it. The build runs in memory from the package's own
// vite.config.ts. A plant adds a here module to the entry and is named. The two
// plugins' builds are held to the same, each from its own vite.config.ts.
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build, type Plugin, type Rolldown } from "vite";
import { beforeAll, describe, expect, it, vi } from "vitest";

const root = fileURLToPath(new URL("..", import.meta.url));

// The limit of a step that runs a whole library build, in setup or in the one
// test that needs a build of its own. It is wide because a build takes seconds
// on a slow machine that runs the other packages' tests beside it.
const buildLimit = 30_000;

// The here view's modules, by any path: a folder or a file named here.
const herePath = /(^|[/\\])here([/\\]|\.[a-z]+$)/;

type Output = Rolldown.OutputChunk | Rolldown.OutputAsset;

async function built(
  plugins: Plugin[] = [],
  from: string = root,
): Promise<Output[]> {
  const result = await build({
    root: from,
    configFile: join(from, "vite.config.ts"),
    logLevel: "silent",
    plugins,
    build: { write: false },
  });
  const outputs = Array.isArray(result) ? result : [result];
  return outputs.flatMap((o) => ("output" in o ? o.output : []));
}

// hereModules is each module of the output whose path is a here module's.
export function hereModules(output: readonly Output[]): string[] {
  return output.flatMap((o) =>
    o.type === "chunk" ? o.moduleIds.filter((id) => herePath.test(id)) : [],
  );
}

// A here module the entry imports, as an import of it would add one.
function plantHere(): Plugin {
  const planted = fileURLToPath(
    new URL("../../core/views/here/plant.ts", import.meta.url),
  );
  return {
    name: "plant-here",
    resolveId: (source) => (source === planted ? planted : null),
    load: (id) =>
      id === planted ? 'export const here = "planted-here";\n' : null,
    transform: (code, id) =>
      id.endsWith("/src/index.ts")
        ? `${code}\nexport { here } from ${JSON.stringify(planted)};\n`
        : null,
  };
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

  it("holds no here module", () => {
    expect(
      shipped.some((o) => o.type === "chunk" && o.moduleIds.length > 10),
    ).toBe(true);
    expect(hereModules(shipped)).toEqual([]);
  });

  // A build of its own: the fault is planted in it.
  it(
    "names a planted here module (the plant for the case above)",
    { timeout: buildLimit },
    async () => {
      const output = await built([plantHere()]);
      expect(hereModules(output)).toEqual([
        expect.stringMatching(/core[/\\]views[/\\]here[/\\]plant\.ts$/),
      ]);
    },
  );
});

describe.each(["plugin-docs", "plugin-portal"])("the %s build", (name) => {
  const from = fileURLToPath(new URL(`../../${name}/`, import.meta.url));

  // Each of the two is the only test of its build: this plugin as it ships, and
  // with the fault planted in it.
  it("holds no here module", { timeout: buildLimit }, async () => {
    const output = await built([], from);
    const ids = output.flatMap((o) => (o.type === "chunk" ? o.moduleIds : []));
    expect(ids.some((id) => /[/\\]src[/\\]index\.ts$/.test(id))).toBe(true);
    expect(hereModules(output)).toEqual([]);
  });

  it(
    "names a planted here module (the plant for the case above)",
    { timeout: buildLimit },
    async () => {
      expect(hereModules(await built([plantHere()], from))).toEqual([
        expect.stringMatching(/core[/\\]views[/\\]here[/\\]plant\.ts$/),
      ]);
    },
  );
});
