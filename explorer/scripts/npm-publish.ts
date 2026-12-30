// The release's publish step: holds the four archives of a folder to the
// registry and publishes with npm those it does not have. npm proves who it is
// by the workflow's own identity, so no token is read or given. With --dry-run
// it says what it would publish and runs no npm.
//
//   node scripts/npm-publish.ts --in <folder> --npm <npm-cli.js>
//     [--registry <url>] [--dry-run]
//
// It is a gate (ts.gates.1): the guard is imported first, an empty subject is
// refused, and the exit code is set, never process.exit.
import "./gate-guard.ts";
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { archivesIn, plan } from "./npm-registry.ts";

const { values } = parseArgs({
  options: {
    in: { type: "string" },
    npm: { type: "string" },
    registry: { type: "string", default: "https://registry.npmjs.org" },
    "dry-run": { type: "boolean", default: false },
  },
});
if (values.in === undefined) throw new Error("--in names no folder");
const npm = values.npm === undefined ? undefined : resolve(values.npm);
if (npm === undefined && !values["dry-run"])
  throw new Error("--npm names no npm-cli.js");

const archives = archivesIn(resolve(values.in));
const { publish, said } = await plan(archives, values.registry);
for (const line of said) process.stdout.write(`${line}\n`);
// npm reads the .npmrc of the folder it runs in, so it runs in an empty one.
const empty = mkdtempSync(join(tmpdir(), "gragas-publish-"));
try {
  for (const archive of publish) {
    const what = `${archive.name}@${archive.version}`;
    if (npm === undefined || values["dry-run"]) {
      process.stdout.write(`${what} would be published\n`);
      continue;
    }
    execFileSync(
      process.execPath,
      [
        npm,
        "publish",
        archive.file,
        "--access",
        "public",
        "--ignore-scripts",
        "--registry",
        values.registry,
      ],
      { cwd: empty, stdio: "inherit" },
    );
    process.stdout.write(`${what} is published\n`);
  }
} finally {
  rmSync(empty, { recursive: true, force: true });
}
process.exitCode = 0;
