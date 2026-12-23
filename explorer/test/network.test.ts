// The network is faked at the network, by handlers built from the contract
// (web.testing.12): only the contract's fixture entry writes a handler, no test
// stubs the fetch, and none mocks a module.
// Holds part of ts.cycle.9: every fake a test starts fails a request no handler
// answers, which msw names.
// Holds part of web.cycle.8: the handlers a test adds are gone after it.
import { globSync, readFileSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
import { describe, expect, it } from "vitest";

const top = new URL("..", import.meta.url);
const root = fileURLToPath(top);

/** Where handlers are written. */
const home = "packages/contract/src/fixtures/";

const spiesFetch = /spyOn\(\s*(?:window|globalThis)\s*,\s*["']fetch["']/;

const refused: readonly Readonly<{
  what: string;
  found: (source: string) => boolean;
}>[] = [
  {
    what: "writes its own handler",
    // msw's root entry holds the handler makers; msw/node and msw/browser,
    // which only listen, are other entries.
    found: (source) => /(?:from|import)\s*\(?\s*["']msw["']/.test(source),
  },
  {
    what: "stubs the network",
    // A spy that only watches is no stub; one that is given an answer is.
    found: (source) =>
      /stubGlobal\(\s*["'](?:fetch|XMLHttpRequest)["']/.test(source) ||
      /\b(?:globalThis|window|self)\s*\.\s*fetch\s*=(?!=)/.test(source) ||
      (spiesFetch.test(source) &&
        /\.mock(?:Implementation|ResolvedValue|RejectedValue|ReturnValue)/.test(
          source,
        )),
  },
  {
    what: "mocks a module",
    found: (source) => /\bvi\s*\.\s*(?:mock|doMock)\s*\(/.test(source),
  },
];

function faults(path: string, source: string): string[] {
  if (path.startsWith(home)) return [];
  return refused
    .filter(({ found }) => found(source))
    .map(({ what }) => `${path}: ${what}`);
}

const made = /\bsetup(?:Worker|Server)\s*\(/g;
const strict = /\bonUnhandled(?:Frame|Request)\s*:\s*["']error["']/g;
/** Fakes a test file makes, less the ones it starts as strict. */
const lax = (source: string): number =>
  Math.max(
    0,
    (source.match(made)?.length ?? 0) - (source.match(strict)?.length ?? 0),
  );

/** The fakes a file adds handlers to, and never resets after each test. */
function kept(source: string): string[] {
  const added = [...source.matchAll(/\b(\w+)\s*\.\s*use\s*\(/g)]
    .map((match) => match[1] ?? "")
    // A dev server's middlewares are no fake of the network.
    .filter((name) => name !== "middlewares");
  return [...new Set(added)].filter(
    (name) =>
      !new RegExp(
        `\\bafterEach\\(\\s*(?:async\\s*)?\\(\\)\\s*=>\\s*\\{?[^}]*?\\b${name}\\.resetHandlers\\(\\)`,
      ).test(source),
  );
}

const paths = globSync("**/*.{ts,tsx,mts}", {
  cwd: root,
  exclude: (path) => /(?:^|[\\/])(?:node_modules|dist)$/.test(path),
})
  // As a URL writes it, with one separator everywhere.
  .map((path) => pathToFileURL(`${root}${path}`).href.slice(top.href.length))
  // This file holds the plants.
  .filter((path) => path !== "test/network.test.ts");

describe("the faked network", () => {
  it("is faked by the contract's handlers alone", () => {
    expect(paths).toContain("browser/data.test.ts");
    expect(
      paths.flatMap((path) =>
        faults(path, readFileSync(`${root}${path}`, "utf8")),
      ),
    ).toEqual([]);
  });

  it("fails a request no handler answers, in every fake a test starts (ts.cycle.9)", () => {
    const tests = paths.filter((path) =>
      /(?:^|\/)(?:test|browser)\//.test(path),
    );
    const read = (path: string): string =>
      readFileSync(`${root}${path}`, "utf8");
    expect(tests.some((path) => read(path).match(made) !== null)).toBe(true);
    expect(tests.filter((path) => lax(read(path)) > 0)).toEqual([]);
  });

  it("has no handler a test adds left after it, in any test (web.cycle.8)", () => {
    const tests = paths.filter((path) =>
      /(?:^|\/)(?:test|browser)\//.test(path),
    );
    const read = (path: string): string =>
      readFileSync(`${root}${path}`, "utf8");
    expect(tests.some((path) => read(path).includes("worker.use("))).toBe(true);
    expect(
      tests.flatMap((path) =>
        kept(read(path)).map((name) => `${path}: ${name}`),
      ),
    ).toEqual([]);
  });

  it.each([
    ["worker.use(one);", ["worker"]],
    ["worker.use(one);\nafterAll(() => worker.resetHandlers());", ["worker"]],
    ["server.use(one);\nafterEach(() => worker.resetHandlers());", ["server"]],
    [
      "worker.use(one);\nafterEach(() => {\n  worker.resetHandlers(one);\n});",
      ["worker"],
    ],
    ["server.use(one);\nafterEach(() => server.resetHandlers());", []],
    ["worker.use(one);\nafterEach(() => {\n  worker.resetHandlers();\n});", []],
  ])("finds the handlers left after %s", (source, names) => {
    expect(kept(source)).toEqual(names);
  });

  it.each([
    ["const w = setupWorker();\nawait w.start({ quiet: true });", 1],
    ['setupServer().listen({ onUnhandledFrame: "warn" });', 1],
    ['setupServer().listen({ onUnhandledFrame: "error" });', 0],
  ])("counts the fakes that let a request pass in %s", (source, count) => {
    expect(lax(source)).toBe(count);
  });

  it.each([
    ['import { http } from "msw";', "writes its own handler"],
    ['const m = await import("msw");', "writes its own handler"],
    ['vi.stubGlobal("fetch", answer);', "stubs the network"],
    [
      'vi.spyOn(globalThis, "fetch").mockResolvedValue(answer);',
      "stubs the network",
    ],
    ["globalThis.fetch = answer;", "stubs the network"],
    ["window.fetch = answer;", "stubs the network"],
    ["self.fetch = answer;", "stubs the network"],
    ['vi.mock("../src/load.ts");', "mocks a module"],
    ['vi.doMock("../messages/defaults.ts", pseudo);', "mocks a module"],
  ])("refuses %s", (source, what) => {
    expect(faults("a.test.ts", source)).toEqual([`a.test.ts: ${what}`]);
  });

  it("takes a spy that watches, and a comparison", () => {
    const watched = 'const asked = vi.spyOn(window, "fetch");';
    const compared = "window.fetch === kept;";
    expect(faults("a.test.ts", `${watched}\n${compared}`)).toEqual([]);
  });

  it("takes a listener, and a handler in the fixtures", () => {
    const listener = 'import { setupWorker } from "msw/browser";';
    expect(faults("a.test.ts", listener)).toEqual([]);
    expect(faults(`${home}answers.ts`, 'import { http } from "msw";')).toEqual(
      [],
    );
  });
});
