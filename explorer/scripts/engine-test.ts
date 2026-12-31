// Runs every explorer test that starts a browser engine, in one engine alone: `node
// scripts/engine-test.ts <chromium|webkit>`, as package.json's test:chromium and test:webkit call it
// after the contract's build. CI runs each engine as a job of its own (Chromium where a change
// lands, WebKit nightly), so each job calls one script and names no project or file itself.
//
// It sets GRAGAS_BROWSER_ENGINES to the one engine (test/engines.ts) and runs, in order, stopping
// at the first that fails:
//   - the workspace's browser projects in that engine (vitest.config.ts: browser-<engine> and plugins-<engine>);
//   - the browser plants (test/browser-plants.test.ts), which prove that project reports each fault;
//   - the standalone page opened from a file (packages/standalone/test/file-journey.test.ts);
//   - the packed element in a plain page (test/packed-packages.test.ts).
// The other node tests and the packages' own tests start no browser; `pnpm run test` runs them.
//
// It is a gate (ts.gates.1): the guard is imported first, a name that is not one engine is
// refused, and the exit code is set, never process.exit.
import "./gate-guard.ts";
import { spawn } from "node:child_process";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { enginesFrom, project } from "../test/engines.ts";

const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const vitest = join(root, "node_modules", "vitest", "vitest.mjs");

const arg = process.argv.slice(2);
if (arg.length !== 1) {
  throw new Error("usage: node scripts/engine-test.ts <chromium|webkit>");
}
const [engine, ...more] = enginesFrom(arg[0]);
if (engine === undefined || more.length > 0) {
  throw new Error(`${JSON.stringify(arg[0])} is not one engine`);
}

// Each run is vitest through this node, so no shell or .cmd shim stands between, on any system.
const runs: { cwd: string; args: string[] }[] = [
  {
    cwd: root,
    args: [
      "run",
      "--project",
      project("browser", engine),
      "--project",
      project("plugins", engine),
      "--project",
      project("browser-dark", engine),
      "--project",
      project("browser-touch", engine),
    ],
  },
  {
    cwd: root,
    args: ["run", "--project", "node", "test/browser-plants.test.ts"],
  },
  {
    cwd: join(root, "packages", "standalone"),
    args: ["run", "test/file-journey.test.ts"],
  },
  {
    cwd: root,
    args: [
      "run",
      "--project",
      "node",
      "test/packed-packages.test.ts",
      "-t",
      "in a plain page",
    ],
  },
];

function run(cwd: string, args: string[]): Promise<number> {
  return new Promise((done, fail) => {
    const child = spawn(process.execPath, [vitest, ...args], {
      cwd,
      stdio: "inherit",
      env: { ...process.env, GRAGAS_BROWSER_ENGINES: engine },
    });
    child.on("error", fail);
    child.on("close", (code, signal) => {
      done(code ?? (signal === null ? 1 : 128));
    });
  });
}

for (const { cwd, args } of runs) {
  process.stdout.write(
    `engine-test ${String(engine)}: vitest ${args.join(" ")} (in ${cwd === root ? "explorer" : "explorer/packages/standalone"})\n`,
  );
  const code = await run(cwd, args);
  if (code !== 0) {
    process.stderr.write(
      `engine-test ${String(engine)}: vitest ${args.join(" ")} ended ${String(code)}\n`,
    );
    process.exitCode = code;
    break;
  }
}
