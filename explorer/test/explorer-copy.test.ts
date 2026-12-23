// The copy the program embeds lists each of its files with its digest, holds
// no file of an earlier run, and has the same bytes from two folders.
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, expect, it } from "vitest";
import { writeCopy } from "../scripts/copy-manifest.ts";

const made: string[] = [];

afterEach(() => {
  for (const dir of made.splice(0)) rmSync(dir, { recursive: true });
});

function tree(files: Record<string, string>): string {
  const root = mkdtempSync(join(tmpdir(), "explorer-copy-"));
  made.push(root);
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), text);
  }
  return root;
}

const sha = (text: string): string =>
  `sha256:${createHash("sha256").update(text).digest("hex")}`;

function copied(): { out: string; manifest: string } {
  const one = tree({
    "NOTICES.txt": "licences",
    "index.html": "page",
    "assets/a.js": "script",
  });
  const two = tree({ "index.js": "element" });
  const out = tree({ ".gitkeep": "", "element/stale.js": "old" });
  writeCopy(
    out,
    [
      { name: "standalone", dist: one },
      { name: "element", dist: two },
    ],
    "v9.8.7",
  );
  return { out, manifest: readFileSync(join(out, "manifest.json"), "utf8") };
}

it("lists each file with its digest, and the tree's", () => {
  const { out, manifest } = copied();
  expect(JSON.parse(manifest)).toEqual({
    version: "v9.8.7",
    digest: sha(
      `${sha("element")}  element/index.js\n` +
        `${sha("licences")}  standalone/NOTICES.txt\n` +
        `${sha("script")}  standalone/assets/a.js\n` +
        `${sha("page")}  standalone/index.html\n`,
    ),
    packagings: [
      {
        name: "element",
        files: [{ path: "index.js", digest: sha("element") }],
      },
      {
        name: "standalone",
        files: [
          { path: "NOTICES.txt", digest: sha("licences") },
          { path: "assets/a.js", digest: sha("script") },
          { path: "index.html", digest: sha("page") },
        ],
      },
    ],
  });
  expect(readFileSync(join(out, "standalone/assets/a.js"), "utf8")).toBe(
    "script",
  );
  expect(existsSync(join(out, "element/stale.js"))).toBe(false);
  expect(existsSync(join(out, ".gitkeep"))).toBe(true);
});

it("writes the same manifest from other folders", () => {
  expect(copied().manifest).toBe(copied().manifest);
});

it("refuses a packaging with no file, and leaves no manifest", () => {
  const out = tree({ "manifest.json": "{}" });
  expect(() => {
    writeCopy(out, [{ name: "element", dist: tree({}) }], "v9.8.7");
  }).toThrow("holds no file");
  expect(existsSync(join(out, "manifest.json"))).toBe(false);
});

it("refuses a page with no licence texts, and leaves no manifest", () => {
  const out = tree({ "manifest.json": "{}" });
  const dist = tree({ "index.html": "page" });
  expect(() => {
    writeCopy(out, [{ name: "standalone", dist }], "v9.8.7");
  }).toThrow("no NOTICES.txt");
  expect(existsSync(join(out, "manifest.json"))).toBe(false);
});

it.each(["explorer.js.map", "src/a.ts", "bin/serve", "index.php"])(
  "refuses %s, which is no static file of the page (web.delivery.7)",
  (path) => {
    const out = tree({ "manifest.json": "{}" });
    const dist = tree({ "index.js": "element", [path]: "planted" });
    expect(() => {
      writeCopy(out, [{ name: "element", dist }], "v9.8.7");
    }).toThrow(`${path} is not a static file`);
    expect(existsSync(join(out, "manifest.json"))).toBe(false);
  },
);
