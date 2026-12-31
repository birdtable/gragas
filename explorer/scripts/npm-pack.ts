// The release's pack step: builds each published package, packs it with pnpm and
// writes to a folder the copy that carries the release's versions; it reads the
// registry, with no credential, for the contract's last number. With
// --placeholders it writes the four empty 0.0.0 archives instead and builds
// nothing. It publishes nothing.
//
//   node scripts/npm-pack.ts --tag vX.Y.Z --out <folder> [--registry <url>]
//   node scripts/npm-pack.ts --placeholders --out <folder>
//
// It is a gate (ts.gates.1): the guard is imported first, an empty subject is
// refused, and the exit code is set, never process.exit.
import "./gate-guard.ts";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseArgs } from "node:util";
import { archivesIn, PACKAGES } from "./npm-registry.ts";
import { contractVersionIn, placeholder, stageRelease } from "./npm-stage.ts";
import { program } from "./program.ts";

const { values } = parseArgs({
  options: {
    tag: { type: "string" },
    out: { type: "string" },
    registry: { type: "string", default: "https://registry.npmjs.org" },
    placeholders: { type: "boolean", default: false },
  },
});
if (values.out === undefined) throw new Error("--out names no folder");
const out = resolve(values.out);
const explorer = fileURLToPath(new URL("..", import.meta.url));
const root = fileURLToPath(new URL("../..", import.meta.url));
const folders = PACKAGES.map((name) =>
  join(explorer, "packages", name.replace("@gragas/", "")),
);

function pnpm(cwd: string, args: string[]): void {
  const [cmd, all] = program("pnpm", args);
  // The archives are production builds whatever the caller's NODE_ENV: under
  // another value Vite builds React's development JSX, which fails in a user's
  // production build, and a published version can't be taken back.
  execFileSync(cmd, all, {
    cwd,
    stdio: "inherit",
    env: { ...process.env, NODE_ENV: "production" },
  });
}

if (values.placeholders) {
  for (const folder of folders) placeholder(folder, join(root, "LICENSE"), out);
} else {
  if (values.tag === undefined) throw new Error("--tag names no tag");
  const line = contractVersionIn(
    readFileSync(join(root, "internal", "model", "book.go"), "utf8"),
  );
  for (const folder of folders) pnpm(folder, ["run", "build"]);
  const scratch = mkdtempSync(join(tmpdir(), "gragas-pack-"));
  try {
    for (const folder of folders)
      pnpm(folder, ["pack", "--pack-destination", scratch]);
    const said = await stageRelease(
      scratch,
      values.tag,
      line,
      out,
      values.registry,
    );
    for (const text of said) process.stdout.write(`${text}\n`);
  } finally {
    rmSync(scratch, { recursive: true, force: true });
  }
}
for (const archive of archivesIn(out))
  process.stdout.write(`${archive.file}\n`);
process.exitCode = 0;
