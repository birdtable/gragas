// The element as a host's bundler gets it, for the browser tests: its own
// library build, written once per run and served at the path this returns. The
// workspace's browser project gives it to the page as a command.
//
// The build is written outside the checkout, in a folder of this process under
// the system's temp folder: a member that writes under explorer/ while another
// runs beside it (the typecheck's write-nothing guard, at the landing's
// concurrency) is a stray. Not node_modules either, whose files the test server
// leaves unlinked to the libraries it prepares. The folder's real path is used,
// as the file system names it, since the server allows and serves a file by
// that path: the temp folder is a link on some systems and a short name on
// others. It is written with forward slashes, as Vite writes a module's id.
import { realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { isAbsolute, join } from "node:path";
import { fileURLToPath } from "node:url";
import { build, normalizePath, type Plugin } from "vite";

const root = fileURLToPath(new URL("..", import.meta.url));

// builtDir is the folder the build is written to, which the browser projects
// allow their server to serve (vitest.config.ts).
export const builtDir = normalizePath(
  join(realpathSync.native(tmpdir()), `gragas-element-build-${process.pid}`),
);

// The build leaves the host's libraries as bare imports, and the temp folder
// has no node_modules above it. In the browser projects' server they resolve
// as they would from the element package, where its dependencies are installed.
export function builtImports(): Plugin {
  return {
    name: "gragas-built-element-imports",
    enforce: "pre",
    resolveId(source, importer, options) {
      if (importer === undefined || !importer.startsWith(`${builtDir}/`)) {
        return null;
      }
      if (source.startsWith(".") || isAbsolute(source)) return null;
      return this.resolve(source, `${root}index.js`, {
        ...options,
        skipSelf: true,
      });
    },
  };
}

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
    return `/@fs/${builtDir.replace(/^\//, "")}/index.js`;
  });
  return once;
}

let onePromise: Promise<string> | undefined;

// The one file a plain page loads (vite.folder.config.ts), React inside.
export function builtFolder(): Promise<string> {
  const outDir = join(builtDir, "folder");
  onePromise ??= build({
    root,
    configFile: `${root}vite.folder.config.ts`,
    logLevel: "silent",
    build: { outDir, emptyOutDir: true },
  }).then(() => {
    process.once("exit", () => {
      rmSync(builtDir, { recursive: true, force: true });
    });
    // As above: on Windows join writes backslashes, and the drive needs a slash
    // before it.
    const served = normalizePath(outDir).replace(/^\//, "");
    return `/@fs/${served}/gragas-element.js`;
  });
  return onePromise;
}
