// Runs every test of the workspace whose root is the current folder: each package's own `test`
// script, then the workspace's own vitest run, the second whatever the first did. package.json's
// test and test:own call it after the contract's build, which still stops them when it fails,
// since nothing after it can mean anything without the contract's dist. Arguments reach the
// workspace's vitest run as they are (--project node, --shard=1/2). A shard of that run before the
// last leaves the packages' own tests out: the last one runs them.
//
// pnpm runs the packages with --no-bail, and with --no-sort too: in dependency order it leaves out
// every package that depends on a red one, without saying so. The last line names what was red.
// A run ended by a signal ends this one, with nothing after it.
//
// It is a gate (ts.gates.1): the guard is imported first and the exit code is set, never
// process.exit.
import "./gate-guard.ts";
import { spawn } from "node:child_process";
import { join } from "node:path";
import { stripVTControlCharacters } from "node:util";
import { program } from "./program.ts";

interface Ended {
  code: number | null;
  signal: NodeJS.Signals | null;
}

// run ends with how the command ended. Given seen, the command's standard output goes on as it
// arrives and to seen as well; given none, the command writes where this script does.
function run(
  cmd: string,
  args: string[],
  seen?: (chunk: string) => void,
): Promise<Ended> {
  return new Promise((done, fail) => {
    const [file, fileArgs] = program(cmd, args);
    const child = spawn(file, fileArgs, {
      stdio: ["inherit", seen === undefined ? "inherit" : "pipe", "inherit"],
    });
    child.stdout?.setEncoding("utf8");
    child.stdout?.on("data", (chunk: string) => {
      process.stdout.write(chunk);
      seen?.(chunk);
    });
    child.on("error", fail);
    child.on("close", (code, signal) => {
      done({ code, signal });
    });
  });
}

async function main(): Promise<void> {
  const red: string[] = [];
  let output = "";
  const earlier = process.argv.some((a) => {
    const at = /^--shard=(\d+)\/(\d+)$/.exec(a);
    return at !== null && at[1] !== at[2];
  });
  const packages = earlier
    ? { code: 0, signal: null }
    : await run(
        "pnpm",
        ["-r", "--no-sort", "--no-bail", "run", "test"],
        (chunk) => {
          output += chunk;
        },
      );
  if (packages.signal !== null) return stopped(packages.signal);
  if (packages.code !== 0) {
    const named = [
      ...stripVTControlCharacters(output).matchAll(/^(.+) test: Failed\r?$/gm),
    ].map((m) => String(m[1]));
    red.push(...(named.length > 0 ? named.sort() : ["the packages' tests"]));
  }
  const workspace = await run(process.execPath, [
    join(process.cwd(), "node_modules", "vitest", "vitest.mjs"),
    "run",
    ...process.argv.slice(2),
  ]);
  if (workspace.signal !== null) return stopped(workspace.signal);
  if (workspace.code !== 0) red.push("the workspace's own vitest run");
  if (red.length === 0) return;
  process.stderr.write(`test-all: red: ${red.join(", ")}\n`);
  process.exitCode = 1;
}

function stopped(signal: NodeJS.Signals): void {
  process.stderr.write(`test-all: stopped by ${signal}\n`);
  process.exitCode = 1;
}

await main();
