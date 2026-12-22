// The iframe entry as a host serves it, for the browser tests: the embed build,
// written once per run outside the checkout, served as it was built under
// /__embed/<set>/, with the documents of that set beside the page. The build is
// served untransformed, so the frame runs what a host would.
import { existsSync, readFileSync, realpathSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { extname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { build, type Plugin } from "vite";
import type { BrowserCommand } from "vitest/node";

const root = fileURLToPath(new URL("..", import.meta.url));
const outDir = join(
  realpathSync(tmpdir()),
  `gragas-embed-build-${process.pid}`,
);

const documents = new Map<string, string>();

const types: Readonly<Record<string, string>> = {
  ".html": "text/html",
  ".js": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".woff2": "font/woff2",
};

export function servedEmbed(): Plugin {
  return {
    name: "gragas-served-embed",
    configureServer(server) {
      server.middlewares.use("/__embed", (req, res) => {
        const path = new URL(req.url ?? "/", "http://embed.invalid").pathname;
        const [, set = "", ...rest] = path.split("/");
        const name = rest.length === 0 ? "index.html" : join(...rest);
        const file = join(outDir, name);
        const held = documents.get(`${set}/${name}`);
        const body =
          held ??
          (!relative(outDir, file).startsWith("..") && existsSync(file)
            ? readFileSync(file)
            : undefined);
        res.statusCode = body === undefined ? 404 : 200;
        res.setHeader("Content-Type", types[extname(name)] ?? "text/plain");
        res.end(body);
      });
    },
  };
}

let once: Promise<void> | undefined;

function built(): Promise<void> {
  once ??= build({
    root,
    configFile: `${root}vite.embed.config.ts`,
    logLevel: "silent",
    build: { outDir, emptyOutDir: true },
  }).then(() => {
    process.once("exit", () => {
      rmSync(outDir, { recursive: true, force: true });
    });
  });
  return once;
}

/** The page's address, with these documents beside it. */
export const builtEmbed: BrowserCommand<
  [set: string, files: readonly { file: string; text: string }[]]
> = async (_context, set, files) => {
  for (const { file, text } of files) documents.set(`${set}/${file}`, text);
  await built();
  return `/__embed/${set}/index.html`;
};
