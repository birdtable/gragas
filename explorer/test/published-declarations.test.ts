// ts.compiler.3, for a bundled build: a published package
// that inlines a private sibling ships a bundle and its compiler-emitted
// declarations, so what a consumer reads must name nothing private. Each such
// package's public declarations (index.d.ts and every file it reaches by a
// relative import) name no @gragas/core and no @gragas/tokens, and its
// manifest's dependencies list no workspace sibling but the contract. The
// declarations are emitted into memory from the package's tsconfig.build.json.
import { readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const packages = fileURLToPath(new URL("../packages/", import.meta.url));
const inlining = ["element"];
const privateNames = ["@gragas/core", "@gragas/tokens"];

// declarations emits a package's .d.ts files into memory, by absolute path.
function declarations(folder: string): Map<string, string> {
  const dir = join(packages, folder);
  const parsed = ts.getParsedCommandLineOfConfigFile(
    join(dir, "tsconfig.build.json"),
    { emitDeclarationOnly: true },
    {
      ...ts.sys,
      onUnRecoverableConfigFileDiagnostic: (d) => {
        throw new Error(ts.flattenDiagnosticMessageText(d.messageText, "\n"));
      },
    },
  );
  if (parsed === undefined) throw new Error(`${folder}: no build config`);
  const program = ts.createProgram({
    rootNames: parsed.fileNames,
    options: parsed.options,
  });
  const out = new Map<string, string>();
  const result = program.emit(undefined, (name, data) => {
    if (name.endsWith(".d.ts")) out.set(resolve(name), data);
  });
  expect(
    result.diagnostics.map((d) =>
      ts.flattenDiagnosticMessageText(d.messageText, "\n"),
    ),
  ).toEqual([]);
  return out;
}

// reached is the entry's declaration and every one it reaches by a relative
// import or export, each with its text.
export function reached(
  files: ReadonlyMap<string, string>,
  entry: string,
): Map<string, string> {
  const out = new Map<string, string>();
  const queue = [entry];
  for (let file = queue.shift(); file !== undefined; file = queue.shift()) {
    const text = files.get(file);
    if (text === undefined || out.has(file)) continue;
    out.set(file, text);
    for (const match of text.matchAll(
      /from\s+"(\.{1,2}\/[^"]+)"|import\("(\.{1,2}\/[^"]+)"\)/g,
    )) {
      const spec = match[1] ?? match[2] ?? "";
      queue.push(
        resolve(dirname(file), spec.replace(/\.(ts|tsx|js)$/, ".d.ts")),
      );
    }
  }
  return out;
}

const ManifestSchema = z.object({
  dependencies: z.record(z.string(), z.string()).optional(),
});

describe.each(inlining)("the published %s", (folder) => {
  it("declares no private sibling in what it exports", () => {
    const files = declarations(folder);
    const entry = [...files.keys()].find((f) =>
      f.endsWith(join(folder, "src", "index.d.ts")),
    );
    if (entry === undefined)
      throw new Error(`${folder}: no index.d.ts emitted`);
    const publicFiles = reached(files, entry);
    expect(publicFiles.size).toBeGreaterThan(1);
    const leaks = [...publicFiles].flatMap(([file, text]) =>
      privateNames
        .filter((name) => text.includes(name))
        .map((name) => `${file} names ${name}`),
    );
    expect(leaks).toEqual([]);
  });

  it("lists no workspace sibling but the contract in its dependencies", () => {
    const manifest = ManifestSchema.parse(
      JSON.parse(readFileSync(join(packages, folder, "package.json"), "utf8")),
    );
    const siblings = Object.keys(manifest.dependencies ?? {}).filter((n) =>
      n.startsWith("@gragas/"),
    );
    expect(siblings).toEqual(["@gragas/contract"]);
  });
});

describe("the declaration walk", () => {
  it("finds a private name in a file the entry reaches, and not in one it does not", () => {
    // Absolute as the system writes it, which is what the walk resolves to.
    const index = resolve("/p/index.d.ts");
    const a = resolve("/p/a.d.ts");
    const files = new Map([
      [index, 'export { a } from "./a.js";\n'],
      [
        a,
        'import type { X } from "@gragas/core";\nexport declare const a: X;\n',
      ],
      [resolve("/p/b.d.ts"), 'export * from "@gragas/core";\n'],
    ]);
    const got = reached(files, index);
    expect([...got.keys()]).toEqual([index, a]);
    expect(got.get(a)).toContain("@gragas/core");
  });
});
