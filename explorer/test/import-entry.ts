// Imports one module in a fresh process and prints what it did at import that
// an exported entry must not (ts.modules.4): a read of a file or of the
// environment, a socket, a timer, a child process. Plain Node, so a browser
// global or a style import fails the import itself. `node import-entry.ts <module>`.
import childProcess from "node:child_process";
import dns from "node:dns";
import fs from "node:fs";
import { registerHooks, syncBuiltinESMExports } from "node:module";
import net from "node:net";
import process from "node:process";
import { fileURLToPath, pathToFileURL } from "node:url";
import ts from "typescript";

// A stack names an ES module by its URL, on every system and for every path.
const here = import.meta.url;
const read = fs.readFileSync.bind(fs);
const found: string[] = [];
const styles: string[] = [];
let watching = false;

/** Records a call unless Node's own loader, the compiler or this file made it. */
function record(what: string): void {
  if (!watching) return;
  const caller = (new Error().stack ?? "")
    .split("\n")
    .slice(1)
    .find((line) => !line.includes(here));
  if (caller === undefined || /node:|[\\/]typescript[\\/]/.test(caller)) return;
  found.push(what);
}

function watch(on: object, names: readonly string[], what: string): void {
  for (const name of names) {
    const real: unknown = Reflect.get(on, name);
    if (typeof real !== "function") continue;
    Reflect.set(
      on,
      name,
      new Proxy(real, {
        apply(target, self, args: unknown[]): unknown {
          record(`${what}: ${name}`);
          return Reflect.apply(target, self, args);
        },
        construct(target, args: unknown[], into): object {
          record(`${what}: ${name}`);
          return Reflect.construct(target, args, into);
        },
      }),
    );
  }
}

// Node strips types, and no JSX: the sources are compiled as they load. A style
// loads as an empty one and is listed, for the entry to own up to.
registerHooks({
  resolve(specifier, context, next) {
    const [path = specifier, query] = specifier.split("?");
    try {
      const done = next(path, context);
      return query === undefined
        ? done
        : { ...done, url: `${done.url}?${query}`, shortCircuit: true };
    } catch (error) {
      // The sources name a sibling .ts file as the .js it compiles to.
      if (!path.startsWith(".") || !path.endsWith(".js")) throw error;
      return next(path.replace(/js$/, "ts"), context);
    }
  },
  load(url, context, next) {
    const [path = url] = url.split("?");
    if (path.endsWith(".css")) {
      styles.push(path.slice(path.lastIndexOf("/") + 1));
      return {
        format: "module",
        source: 'export default "";',
        shortCircuit: true,
      };
    }
    if (!/\.tsx?$/.test(path)) return next(url, context);
    // A bundler writes import.meta.env into what it ships, as it does NODE_ENV.
    const source = read(fileURLToPath(url), "utf8").replaceAll(
      "import.meta.env",
      "({})",
    );
    const { outputText } = ts.transpileModule(source, {
      fileName: fileURLToPath(url),
      compilerOptions: {
        jsx: ts.JsxEmit.ReactJSX,
        module: ts.ModuleKind.ESNext,
        target: ts.ScriptTarget.ESNext,
        verbatimModuleSyntax: true,
      },
    });
    return { format: "module", source: outputText, shortCircuit: true };
  },
});

watch(
  fs,
  ["readFileSync", "readFile", "readdirSync", "readdir", "openSync", "open"],
  "file read",
);
watch(fs, ["existsSync", "statSync", "stat", "createReadStream"], "file read");
watch(fs.promises, ["readFile", "readdir", "open", "stat"], "file read");
watch(net.Socket.prototype, ["connect"], "socket");
watch(net.Server.prototype, ["listen"], "socket");
watch(dns, ["lookup", "resolve"], "network");
watch(globalThis, ["fetch", "WebSocket", "EventSource"], "network");
watch(globalThis, ["setTimeout", "setInterval", "setImmediate"], "timer");
watch(
  childProcess,
  [
    "spawn",
    "spawnSync",
    "exec",
    "execSync",
    "execFile",
    "execFileSync",
    "fork",
  ],
  "child process",
);
syncBuiltinESMExports();

// A bundler writes NODE_ENV into what it ships, so a library's read of it is no
// read at run time.
process.env = new Proxy(process.env, {
  get(env, key): unknown {
    if (typeof key === "string" && key !== "NODE_ENV")
      record(`environment read: ${key}`);
    return Reflect.get(env, key);
  },
});

// Node has a few of the browser's globals, which a browser-less entry may not
// lean on either; window and document it lacks by itself.
for (const name of ["navigator", "localStorage", "sessionStorage"])
  Reflect.deleteProperty(globalThis, name);

const module = process.argv[2];
if (module === undefined) throw new Error("usage: import-entry.ts <module>");
watching = true;
await import(pathToFileURL(module).href);
watching = false;
process.stdout.write(`${JSON.stringify({ found, styles })}\n`);
