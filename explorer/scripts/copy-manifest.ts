// The copy of the explorer the program embeds: each packaging's built folder
// under its name, and manifest.json, which lists every file with its digest.
// The same packagings and version give the same bytes wherever they are read
// from: the paths are relative and sorted, and no time is written.
import { createHash } from "node:crypto";
import {
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { join } from "node:path";

export interface Packaging {
  /** The folder of the copy it is written to. */
  name: string;
  /** Its built folder. */
  dist: string;
}

interface Entry {
  path: string;
  digest: string;
}

export const manifestName = "manifest.json";

// A packaging with a page ships other people's code and fonts as files, so
// their licence texts go beside it. A packaging with no page carries them in
// its script.
const page = "index.html";
const notices = "NOTICES.txt";

// The copy is static files a browser reads as they are (web.delivery.7): a file
// of another kind, such as a source map or a program, is not embedded.
const served = /\.(css|html|js|woff2)$/;

const digest = (bytes: Buffer | string): string =>
  `sha256:${createHash("sha256").update(bytes).digest("hex")}`;

const byName = (a: string, b: string): number => (a < b ? -1 : a > b ? 1 : 0);

// files is the path of each file under dir, after prefix, with "/" on every
// system.
function files(dir: string, prefix = ""): string[] {
  return readdirSync(join(dir, prefix), { withFileTypes: true })
    .flatMap((entry) => {
      const path = `${prefix}${entry.name}`;
      if (entry.isDirectory()) return files(dir, `${path}/`);
      return entry.isFile() ? [path] : [];
    })
    .sort(byName);
}

/** Takes away what an earlier run wrote to out, the manifest first. */
export function clearCopy(out: string, names: readonly string[]): void {
  for (const name of [manifestName, ...names]) {
    rmSync(join(out, name), { recursive: true, force: true });
  }
}

/**
 * Writes the copy to out, and its manifest last, so that a run that stopped
 * leaves no copy a reader would take for a whole one. The manifest's digest is
 * over one line "<digest>  <packaging>/<path>" for each file, in order.
 */
export function writeCopy(
  out: string,
  packagings: readonly Packaging[],
  version: string,
): void {
  if (packagings.length === 0)
    throw new Error("no packaging to copy: a copy of nothing is not a copy");
  const sorted = [...packagings].sort((a, b) => byName(a.name, b.name));
  clearCopy(
    out,
    sorted.map((p) => p.name),
  );
  let tree = "";
  const listed = sorted.map(({ name, dist }) => {
    const built = files(dist);
    if (built.includes(page) && !built.includes(notices)) {
      throw new Error(`${name}: ${dist} holds ${page} and no ${notices}`);
    }
    const other = built.find((path) => path !== notices && !served.test(path));
    if (other !== undefined) {
      throw new Error(`${name}: ${other} is not a static file of the page`);
    }
    const entries: Entry[] = built.map((path) => {
      const bytes = readFileSync(join(dist, path));
      const to = join(out, name, path);
      mkdirSync(join(to, ".."), { recursive: true });
      writeFileSync(to, bytes);
      const entry = { path, digest: digest(bytes) };
      tree += `${entry.digest}  ${name}/${path}\n`;
      return entry;
    });
    if (entries.length === 0) throw new Error(`${name}: ${dist} holds no file`);
    return { name, files: entries };
  });
  const manifest = { version, digest: digest(tree), packagings: listed };
  writeFileSync(
    join(out, manifestName),
    `${JSON.stringify(manifest, null, 2)}\n`,
  );
}
