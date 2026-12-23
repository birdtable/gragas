// The documents' types come from the published contract, never written again by
// hand (web.states.7): outside packages/contract, no interface and no type
// literal lists a document's fields with types that take the document's values.
// A type derived from the contract's, by Pick or a mapped type, lists none.
import { globSync } from "node:fs";
import { fileURLToPath, pathToFileURL } from "node:url";
import ts from "typescript";
import { beforeAll, describe, expect, it } from "vitest";

const top = new URL("..", import.meta.url);
const root = fileURLToPath(top);
const contract = "packages/contract/";

/** Fields of the plants, none of them a file on disk. */
const plantPath = "packages/core/planted-shapes.ts";
const plants = `import type { ReportDocumentDrift as Drift } from "@gragas/contract";
export interface Whole { readonly entry: string; readonly kind: Drift["kind"] }
export interface Part { rule: string; tool: string; key: string | null }
export function taken(row: { rule: string; tool: string; key?: string }): string { return row.rule; }
export type Derived = Readonly<Pick<Drift, "entry" | "kind">>;
export interface Added { entry: string; kind: string; destination: string }
export interface Other { entry: number; kind: string }
export interface Loose { entry: unknown; kind: unknown }
export interface Short { rule: string; reason: string }
export interface Behaves { entry: string; kind: string; open(): void }
export interface Chip { kind: string; text: string }
`;

interface Shape {
  readonly name: string;
  readonly fields: ReadonlyMap<string, ts.Type>;
}

/** Every object the contract's exported types are made of. */
function shapes(checker: ts.TypeChecker, index: ts.SourceFile): Shape[] {
  const found: Shape[] = [];
  const seen = new Set<ts.Type>();
  const isList = (type: ts.Type): type is ts.TypeReference =>
    checker.isArrayType(type) || checker.isTupleType(type);
  const walk = (type: ts.Type, name: string): void => {
    if (seen.has(type)) return;
    seen.add(type);
    if (type.isUnion() || type.isIntersection()) {
      for (const one of type.types) walk(one, name);
      return;
    }
    if (isList(type)) {
      for (const one of checker.getTypeArguments(type)) {
        walk(one, name);
      }
      return;
    }
    if (!(type.flags & ts.TypeFlags.Object)) return;
    const properties = checker.getPropertiesOfType(type);
    const library = properties.some((property) =>
      property.declarations?.[0]
        ?.getSourceFile()
        .fileName.includes("typescript/lib"),
    );
    if (library || properties.length === 0) return;
    const fields = new Map(
      properties.map((p) => [p.name, checker.getTypeOfSymbol(p)]),
    );
    found.push({ name, fields });
    for (const [field, one] of fields) walk(one, `${name}.${field}`);
  };
  const exports = checker.getSymbolAtLocation(index);
  if (exports === undefined) throw new Error("the contract exports nothing");
  for (let symbol of checker.getExportsOfModule(exports)) {
    if (symbol.flags & ts.SymbolFlags.Alias) {
      symbol = checker.getAliasedSymbol(symbol);
    }
    if (symbol.flags & (ts.SymbolFlags.TypeAlias | ts.SymbolFlags.Interface)) {
      walk(checker.getDeclaredTypeOfSymbol(symbol), symbol.name);
    }
  }
  return found;
}

/** Whether a field written by hand takes what the document holds there. */
function takes(checker: ts.TypeChecker, hand: ts.Type, held: ts.Type): boolean {
  const open = ts.TypeFlags.Any | ts.TypeFlags.Unknown;
  // A field typed as anything restates no type.
  if (hand.flags & open) return false;
  return checker.isTypeAssignableTo(
    checker.getNonNullableType(held),
    checker.getNonNullableType(hand),
  );
}

/** The document shape a type's members write again, if they do. Three fields of
 * one shape are a restatement. Two are one only as the shape's every field with
 * the very same types: a kind and a text, or a rule and a reason, are words many
 * types share. */
function restates(
  checker: ts.TypeChecker,
  members: ts.NodeArray<ts.TypeElement>,
  known: readonly Shape[],
): Shape | undefined {
  const own: [string, ts.Type][] = [];
  for (const member of members) {
    if (!ts.isPropertySignature(member) || member.type === undefined) {
      return undefined;
    }
    const name = member.name.getText().replaceAll(/["']/g, "");
    own.push([name, checker.getTypeFromTypeNode(member.type)]);
  }
  if (own.length < 2) return undefined;
  return known.find((shape) => {
    const whole = own.length === shape.fields.size;
    if (own.length < 3 && !whole) return false;
    return own.every(([name, type]) => {
      const held = shape.fields.get(name);
      if (held === undefined || !takes(checker, type, held)) return false;
      return own.length >= 3 || takes(checker, held, type);
    });
  });
}

function restatements(
  checker: ts.TypeChecker,
  file: ts.SourceFile,
  path: string,
  known: readonly Shape[],
): string[] {
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    if (ts.isInterfaceDeclaration(node) || ts.isTypeLiteralNode(node)) {
      const shape = restates(checker, node.members, known);
      if (shape !== undefined) {
        const at = file.getLineAndCharacterOfPosition(node.getStart());
        found.push(`${path}:${String(at.line + 1)} restates ${shape.name}`);
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(file);
  return found;
}

const paths = globSync("{packages,browser}/**/*.{ts,tsx}", {
  cwd: root,
  exclude: (path) => /(?:^|[\\/])(?:node_modules|dist)$/.test(path),
})
  // As a URL writes it, with one separator everywhere.
  .map((path) => pathToFileURL(`${root}${path}`).href.slice(top.href.length))
  .filter((path) => !path.startsWith(contract));

describe("the documents' shapes", () => {
  let held: (path: string) => string[];

  beforeAll(() => {
    const config = ts.getParsedCommandLineOfConfigFile(
      `${root}tsconfig.json`,
      {},
      { ...ts.sys, onUnRecoverableConfigFileDiagnostic: () => undefined },
    );
    if (config === undefined) throw new Error("no tsconfig.json");
    const options = { ...config.options, noEmit: true };
    const host = ts.createCompilerHost(options);
    const onDisk = {
      exists: host.fileExists.bind(host),
      read: host.readFile.bind(host),
    };
    // By its end: the compiler writes the separators its own way.
    const isPlant = (name: string): boolean => name.endsWith(plantPath);
    host.fileExists = (name) => isPlant(name) || onDisk.exists(name);
    host.readFile = (name) => (isPlant(name) ? plants : onDisk.read(name));
    const program = ts.createProgram(
      [...paths, plantPath, `${contract}src/index.ts`].map((p) => root + p),
      options,
      host,
    );
    const checker = program.getTypeChecker();
    const source = (path: string): ts.SourceFile => {
      const file = program.getSourceFile(root + path);
      if (file === undefined) throw new Error(`no source for ${path}`);
      return file;
    };
    const known = shapes(checker, source(`${contract}src/index.ts`));
    held = (path) => restatements(checker, source(path), path, known);
  }, 120_000);

  it("are written by the contract alone", () => {
    expect(paths).toContain("packages/core/data/states.ts");
    expect(paths.flatMap((path) => held(path))).toEqual([]);
  });

  it("finds a shape written again, and leaves what is derived or other", () => {
    const lines = held(plantPath).map((fault) =>
      Number(fault.slice(plantPath.length + 1).split(" ")[0]),
    );
    // Whole, Part and the parameter's literal.
    expect(lines).toEqual([2, 3, 4]);
  });
});
