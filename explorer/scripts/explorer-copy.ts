// Builds the explorer's packagings and writes the copy the program embeds:
// `node scripts/explorer-copy.ts <out> -- <pnpm command> [args...]`, as the
// `explorer-copy` task calls it. VITE_GRAGAS_VERSION is the version of the
// program the copy goes into, which each build writes into its script.
//
// It is a gate (ts.gates.1): the guard is imported first, a missing version or
// command is refused, and the exit code is set, never process.exit.
import "./gate-guard.ts";
import { spawn } from "node:child_process";
import { rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { clearCopy, writeCopy } from "./copy-manifest.ts";
import { program } from "./program.ts";

const packages = resolve(
  fileURLToPath(new URL("../packages", import.meta.url)),
);

const builds = [
  { name: "standalone", pkg: "standalone", script: "build", dist: "dist" },
  {
    name: "embed",
    pkg: "standalone",
    script: "build:embed",
    dist: "dist-embed",
  },
  {
    name: "element",
    pkg: "element",
    script: "build:folder",
    dist: "dist-folder",
  },
];

function run(cmd: string, args: string[]): Promise<number> {
  return new Promise((resolveRun, reject) => {
    const [file, fileArgs] = program(cmd, args);
    // The copy is a production build whatever the caller's NODE_ENV: any other
    // value makes Vite write the folder's absolute path into the scripts.
    const child = spawn(file, fileArgs, {
      stdio: "inherit",
      env: { ...process.env, NODE_ENV: "production" },
    });
    child.on("error", reject);
    child.on("close", (code) => {
      resolveRun(code ?? 1);
    });
  });
}

async function main(): Promise<void> {
  const [out, dashes, cmd, ...args] = process.argv.slice(2);
  if (out === undefined || dashes !== "--" || cmd === undefined) {
    throw new Error(
      "usage: explorer-copy.ts <out> -- <pnpm command> [args...]",
    );
  }
  const version = process.env["VITE_GRAGAS_VERSION"] ?? "";
  if (version === "") throw new Error("VITE_GRAGAS_VERSION is not set");
  const dists = builds.map(({ name, pkg, dist }) => ({
    name,
    dist: join(packages, pkg, dist),
  }));
  clearCopy(
    resolve(out),
    dists.map((d) => d.name),
  );
  // Two of the builds keep what their folder already holds.
  for (const { dist } of dists) rmSync(dist, { recursive: true, force: true });
  for (const { pkg, script } of builds) {
    const code = await run(cmd, [
      ...args,
      "--filter",
      `@gragas/${pkg}`,
      "run",
      script,
    ]);
    if (code !== 0) {
      process.exitCode = code;
      return;
    }
  }
  writeCopy(resolve(out), dists, version);
}

await main();
