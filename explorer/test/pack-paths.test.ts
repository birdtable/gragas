// scripts/folder-paths.ts finds a folder of the building machine in an
// archive's files, on made-up ones here. scripts/pack-paths.ts asks it of the
// real archives, on GitHub Actions alone, and anywhere else fails before it
// builds.
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { folderPaths } from "../scripts/folder-paths.ts";

const files = (text: string): Map<string, Buffer> =>
  new Map([
    ["package/package.json", Buffer.from('{ "name": "made-up" }\n')],
    ["package/dist/index.js", Buffer.from(`export {};\n${text}\n`)],
  ]);
const planted = ["package/dist/index.js:2"];

describe("scripts/folder-paths.ts", () => {
  it.each([
    ["an absolute path", "// /srv/made-up/work/a.js"],
    ["a path relative to another folder", "// ../../../srv/made-up/work/a.js"],
  ])("names the file and the line of %s", (_, text) => {
    expect(folderPaths(files(text), ["/srv/made-up"])).toEqual(planted);
  });

  it.each([
    ["with its drive", String.raw`// D:\Build\made-up\work\a.js`],
    ["escaped in a string", String.raw`"D:\\Build\\made-up\\work\\a.js"`],
    ["with forward slashes", "// d:/build/made-up/work/a.js"],
    ["relative, with no drive", "// ../../Build/made-up/work/a.js"],
  ])("names a Windows path %s", (_, text) => {
    expect(folderPaths(files(text), [String.raw`D:\Build\made-up`])).toEqual(
      planted,
    );
  });

  it("looks for every folder it is given", () => {
    expect(
      folderPaths(files("// /srv/checkout/a.js"), [
        "/srv/made-up",
        "/srv/checkout/",
      ]),
    ).toEqual(planted);
  });

  it("passes a path inside the repository and a folder of a longer name", () => {
    const text = "// ../../node_modules/.pnpm/a@1.0.0 /srv/made-up-too/a.js";
    expect(folderPaths(files(text), ["/srv/made-up"])).toEqual([]);
  });

  it.each(["/", "/root", "C:\\", ""])("refuses to look for %j", (folder) => {
    expect(() => folderPaths(files(""), [folder])).toThrow("too near the root");
  });
});

describe("scripts/pack-paths.ts", () => {
  it("fails off GitHub Actions and says that nothing was checked", () => {
    const script = fileURLToPath(
      new URL("../scripts/pack-paths.ts", import.meta.url),
    );
    const done = spawnSync(process.execPath, [script], {
      encoding: "utf8",
      env: { ...process.env, GITHUB_ACTIONS: "" },
    });
    expect(done.status).toBe(1);
    expect(done.stdout).toBe("");
    expect(done.stderr).toContain("pack-paths.ts: no package was built");
  });
});
