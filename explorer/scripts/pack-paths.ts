// Builds and packs, in this checkout, each package other code imports, and
// refuses an archive that names a folder of the machine that built it: the
// checkout or the home folder. test/packed-packages.test.ts packs a copy whose
// libraries are links into the checkout, so it cannot tell; a build in the
// checkout is what a release packs.
//
// It writes each package's dist, so it runs on GitHub Actions alone, where the
// checkout is the run's own. Anywhere else it fails and says that it did not
// run. It is a gate (ts.gates.1): the guard is imported first, an empty subject
// is refused, and the exit code is set, never process.exit. It publishes
// nothing.
import "./gate-guard.ts";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, readdirSync, rmSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import * as z from "zod";
import { folderPaths } from "./folder-paths.ts";
import { pnpmEnv } from "./pnpm-env.ts";
import { program } from "./program.ts";
import { readUstar } from "./ustar.ts";

if (process.env["GITHUB_ACTIONS"] !== "true")
  throw new Error(
    "no package was built or checked: this check runs on GitHub Actions alone (GITHUB_ACTIONS is not true)",
  );

const explorer = fileURLToPath(new URL("..", import.meta.url));
const checkout = fileURLToPath(new URL("../..", import.meta.url));

// A package that names the repository it is published from is one of them;
// test/packed-packages.test.ts holds each of the four to that field.
const ManifestSchema = z.object({ repository: z.unknown().optional() });
const published = readdirSync(join(explorer, "packages")).filter((name) => {
  const file = join(explorer, "packages", name, "package.json");
  const manifest = ManifestSchema.parse(JSON.parse(readFileSync(file, "utf8")));
  return manifest.repository !== undefined;
});
if (published.length === 0)
  throw new Error("no package names a repository: nothing to pack");

const env = { ...pnpmEnv(explorer), pnpm_config_offline: "true" };
function pnpm(name: string, args: string[]): void {
  const [cmd, all] = program("pnpm", args);
  execFileSync(cmd, all, {
    cwd: join(explorer, "packages", name),
    env,
    stdio: "inherit",
  });
}

const scratch = mkdtempSync(join(tmpdir(), "gragas-pack-paths-"));
const found: string[] = [];
try {
  for (const name of published) pnpm(name, ["run", "build"]);
  for (const name of published) {
    const out = mkdtempSync(join(scratch, "archive-"));
    pnpm(name, ["pack", "--pack-destination", out]);
    const [archive, ...more] = readdirSync(out);
    if (archive === undefined || more.length > 0)
      throw new Error(`${name}: pnpm pack did not leave one archive`);
    const files = readUstar(readFileSync(join(out, archive)));
    if (files.size === 0) throw new Error(`${name}: the archive is empty`);
    for (const at of folderPaths(files, [checkout, homedir()]))
      found.push(`${name}: ${at} names a folder of the building machine`);
  }
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
if (found.length > 0) throw new Error(found.join("\n"));
process.stdout.write(
  `pack-paths.ts: ${published.join(", ")}: no archive names a folder of the building machine\n`,
);
process.exitCode = 0;
