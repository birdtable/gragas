// The element as a host's bundler gets it, for the browser tests: its own
// library build, written once per run into its .vitest folder (ignored by git;
// not node_modules, whose files the test server leaves unlinked to the
// libraries it prepares), and served at the path this returns. The workspace's
// browser project gives it to the page as a command.
import { fileURLToPath } from "node:url";
import { build } from "vite";

const root = fileURLToPath(new URL("..", import.meta.url));
let once: Promise<string> | undefined;

export function builtElement(): Promise<string> {
  const outDir = `${root}.vitest/built`;
  once ??= build({
    root,
    configFile: `${root}vite.config.ts`,
    logLevel: "silent",
    build: { outDir, emptyOutDir: true },
  }).then(() => `/@fs${outDir}/index.js`);
  return once;
}
