// The element as a host's bundler gets it, for the browser tests: its own
// library build, written once per run and served at the path this returns. The
// workspace's browser project gives it to the page as a command.
//
// The build is written outside the checkout, in a folder of this process under
// the system's temp folder: a member that writes under explorer/ while another
// runs beside it (the typecheck's write-nothing guard, at the landing's
// concurrency) is a stray. Not node_modules either, whose files the test server
// leaves unlinked to the libraries it prepares. The folder's real path is used,
// since the server allows and serves a file by its real path, and the temp
// folder is a link on some systems.
import { realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "vite";

const root = fileURLToPath(new URL("..", import.meta.url));

// builtDir is the folder the build is written to, which the browser projects
// allow their server to serve (vitest.config.ts).
export const builtDir = join(
  realpathSync(tmpdir()),
  `gragas-element-build-${process.pid}`,
);

let once: Promise<string> | undefined;

export function builtElement(): Promise<string> {
  once ??= build({
    root,
    configFile: `${root}vite.config.ts`,
    logLevel: "silent",
    build: { outDir: builtDir, emptyOutDir: true },
  }).then(() => {
    process.once("exit", () => {
      rmSync(builtDir, { recursive: true, force: true });
    });
    return `/@fs${builtDir}/index.js`;
  });
  return once;
}
