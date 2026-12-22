// ts.type-safety.5: what core exports carries no `any`, no `unknown` and no
// untyped record. The scan asks the compiler, so an alias is read as what it
// stands for.
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const core = fileURLToPath(new URL("../packages/core/", import.meta.url));
const loosely = ts.TypeFlags.Any | ts.TypeFlags.Unknown;
/** Types with nothing inside them, which the cap does not count. */
const bare =
  ts.TypeFlags.StringLike |
  ts.TypeFlags.NumberLike |
  ts.TypeFlags.BooleanLike |
  ts.TypeFlags.BigIntLike |
  ts.TypeFlags.ESSymbolLike |
  ts.TypeFlags.VoidLike |
  ts.TypeFlags.Null |
  ts.TypeFlags.Never;
/** What a consumer passes or reads of these is their first argument alone. */
const iterables = /^(Iterable|AsyncIterable|Iterator|IterableIterator)$/;

const isReference = (type: ts.Type): type is ts.TypeReference =>
  "target" in type;

/** A path under the folder, both sides in this system's own form. */
const under = (folder: string, file: string): boolean => {
  const from = path.relative(folder, file);
  return !from.startsWith("..") && !path.isAbsolute(from);
};

/** Each export of the files `mine` names that leaks a loose type, and where. */
function leaks(program: ts.Program, mine: (file: string) => boolean): string[] {
  const checker = program.getTypeChecker();
  const ours = (node: ts.Node): boolean => mine(node.getSourceFile().fileName);
  const loose = (type: ts.Type, seen: Set<ts.Type>): string | undefined => {
    if (type.flags & loosely) return checker.typeToString(type);
    if (type.flags & bare || seen.has(type)) return undefined;
    // Red, so nothing passes unread.
    if (seen.size >= 400) return "more than 400 types to read";
    seen.add(type);
    const within = (types: readonly ts.Type[]): string | undefined => {
      for (const t of types) {
        const found = loose(t, seen);
        if (found !== undefined) return found;
      }
      return undefined;
    };
    if (type.isUnionOrIntersection()) return within(type.types);
    const index = type.getStringIndexType();
    if (index !== undefined && index.flags & loosely) return "untyped record";
    const symbol = type.aliasSymbol ?? type.getSymbol();
    const declaration = symbol?.declarations?.[0];
    // React's own element and node types say `unknown` inside themselves.
    if (declaration?.getSourceFile().fileName.includes("/@types/react/")) {
      return undefined;
    }
    const given = [
      ...(type.aliasTypeArguments ?? []),
      ...(isReference(type) ? checker.getTypeArguments(type) : []),
    ];
    const args = within(
      iterables.test(symbol?.name ?? "") ? given.slice(0, 1) : given,
    );
    if (args !== undefined) return args;
    for (const signature of [
      ...type.getCallSignatures(),
      ...type.getConstructSignatures(),
    ]) {
      if (signature.declaration && ours(signature.declaration)) {
        const found = within([
          ...signature.getParameters().map((p) => checker.getTypeOfSymbol(p)),
          signature.getReturnType(),
        ]);
        if (found !== undefined) return found;
      }
    }
    for (const property of type.getProperties()) {
      const at = property.declarations?.[0];
      if (at === undefined || !ours(at)) continue;
      const found = loose(
        checker.getTypeOfSymbolAtLocation(property, at),
        seen,
      );
      if (found !== undefined) return `.${property.name} ${found}`;
    }
    return undefined;
  };
  return program.getSourceFiles().flatMap((file) => {
    const module = mine(file.fileName)
      ? checker.getSymbolAtLocation(file)
      : undefined;
    if (module === undefined) return [];
    return checker.getExportsOfModule(module).flatMap((exported) => {
      const at = exported.declarations?.[0];
      // A re-export is read where it is declared.
      if (
        at?.getSourceFile() !== file ||
        exported.flags & ts.SymbolFlags.Alias
      ) {
        return [];
      }
      const type =
        exported.flags & ts.SymbolFlags.Value
          ? checker.getTypeOfSymbolAtLocation(exported, at)
          : checker.getDeclaredTypeOfSymbol(exported);
      const found = loose(type, new Set());
      const name = path.basename(file.fileName);
      return found === undefined ? [] : [`${name} ${exported.name}: ${found}`];
    });
  });
}

describe("ts.type-safety.5", () => {
  it("holds: core's exports are typed through", () => {
    const config = ts.getParsedCommandLineOfConfigFile(
      path.join(core, "tsconfig.json"),
      {},
      {
        ...ts.sys,
        onUnRecoverableConfigFileDiagnostic: (d) => {
          throw new Error(ts.flattenDiagnosticMessageText(d.messageText, "\n"));
        },
      },
    );
    if (config === undefined) throw new Error("core has no tsconfig.json");
    const shipped = (file: string): boolean =>
      under(core, file) &&
      !/node_modules|\/test\/|\.(test|stories)\./.test(file);
    expect(config.fileNames.filter(shipped).length).toBeGreaterThan(30);
    const program = ts.createProgram(config.fileNames, config.options);
    expect(leaks(program, shipped)).toEqual([]);
  }, 60_000);

  it("a plant is red, through an alias too, and a typed export is not", () => {
    const folder = mkdtempSync(path.join(tmpdir(), "gragas-signatures-"));
    const file = path.join(folder, "plant.ts");
    writeFileSync(
      file,
      [
        "type Bag = Record<string, unknown>;",
        "export function a(bag: Bag): void { void bag; }",
        "export function b(text: string): unknown { return text; }",
        "export interface C { readonly list: readonly any[] }",
        "export function d(pairs: Iterable<string>): Record<string, string> {",
        "  return Object.fromEntries([...pairs].map((p) => [p, p]));",
        "}",
        // More types than the cap reads.
        `export type E = ${Array.from({ length: 420 }, (_, i) => `{ k${String(i)}: 1 }`).join(" | ")};`,
      ].join("\n"),
    );
    const program = ts.createProgram([file], {
      strict: true,
      noEmit: true,
      target: ts.ScriptTarget.ES2023,
    });
    const found = leaks(program, (f) => under(folder, f));
    rmSync(folder, { recursive: true });
    expect(found.map((line) => line.split(" ")[1])).toEqual([
      "a:",
      "b:",
      "C:",
      "E:",
    ]);
  });
});
