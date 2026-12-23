// The one file a plain page loads (vite.folder.config.ts), built in memory:
// nothing is left to the host, React inside is its production build, and the
// head of the file carries the licence notice of each library inlined.
import { fileURLToPath } from "node:url";
import { build, type Rolldown } from "vite";
import { beforeAll, describe, expect, it } from "vitest";
import { noticeHead } from "../folder-notices.ts";

const root = fileURLToPath(new URL("..", import.meta.url));

async function chunk(): Promise<Rolldown.OutputChunk> {
  const result = await build({
    root,
    configFile: `${root}vite.folder.config.ts`,
    logLevel: "silent",
    build: { write: false },
  });
  const all = (Array.isArray(result) ? result : [result]).flatMap((r) =>
    "output" in r ? r.output : [],
  );
  const [only, ...more] = all;
  if (only?.type !== "chunk" || more.length > 0)
    throw new Error(`want one chunk, got ${all.map((o) => o.fileName).join()}`);
  return only;
}

describe("the folder build", () => {
  let made: Rolldown.OutputChunk;

  // A whole production build, React inside: it is setup, so no test's limit
  // counts it. Its own limit is wide because it takes seconds on a slow machine
  // that runs the other packages' tests beside it.
  beforeAll(async () => {
    made = await chunk();
  }, 30_000);

  it("writes one file, with React's notice at its head", () => {
    expect(made.imports).toEqual([]);
    expect(made.code.startsWith("/*!\n## ")).toBe(true);
    const head = made.code.slice(0, made.code.indexOf("\n*/\n"));
    expect(head).toContain("\n## react@");
    expect(head).toContain("\n## react-dom@");
    // Vitest runs under NODE_ENV=test, which alone would give development JSX.
    expect(made.code.includes("jsxDEV")).toBe(false);
  });
});

describe("the notice head", () => {
  const notices = "# Notices\n\n## left@1.0.0\n\nA */ licence.\n";
  const id = "/w/node_modules/left/index.js";

  it("gives each bundled library its section, unable to close the comment", () => {
    expect(noticeHead([id, id, "/w/src/a.ts"], notices, () => "1.0.0")).toBe(
      "/*!\n## left@1.0.0\n\nA * / licence.\n*/\n",
    );
  });

  it("refuses a bundled library that has no section", () => {
    expect(() => noticeHead([id], notices, () => "2.0.0")).toThrow(
      "no section for left@2.0.0",
    );
  });
});
