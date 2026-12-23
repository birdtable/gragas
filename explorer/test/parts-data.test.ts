// The parts catalogue as data (web.parts.11): packages/core/parts/catalogue.json
// says each part's file, props, states, stack and accessibility state. It is
// made here from the sources, and is red when it no longer fits them. That
// every part and prop used resolves is the type check's to hold.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { basename, dirname } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { expect, test } from "vitest";

const parts = fileURLToPath(
  new URL("../packages/core/parts/", import.meta.url),
);
const data = `${parts}catalogue.json`;
const stories = (part: string): string => `${parts}${part}/${part}.stories.tsx`;
// A part is a folder with its stories.
const names = readdirSync(parts)
  .filter((name) => existsSync(stories(name)))
  .sort();

const program = ts.createProgram(names.map(stories), {
  jsx: ts.JsxEmit.ReactJSX,
  module: ts.ModuleKind.ESNext,
  moduleResolution: ts.ModuleResolutionKind.Bundler,
  allowImportingTsExtensions: true,
  noEmit: true,
  strict: true,
  target: ts.ScriptTarget.ESNext,
});
const checker = program.getTypeChecker();

/** A property of the stories' meta, whatever holds it. */
function assigned(part: string, name: string): ts.Expression | undefined {
  let found: ts.Expression | undefined;
  const walk = (node: ts.Node): void => {
    if (ts.isPropertyAssignment(node) && node.name.getText() === name) {
      found = node.initializer;
    }
    if (ts.isShorthandPropertyAssignment(node) && node.name.text === name) {
      found = node.name;
    }
    ts.forEachChild(node, walk);
  };
  const source = program.getSourceFile(stories(part));
  if (source !== undefined) walk(source);
  return found;
}

/** The symbol the stories file names as its meta's component. */
function component(part: string): ts.Symbol {
  const named = assigned(part, "component");
  const symbol =
    named === undefined ? undefined : checker.getSymbolAtLocation(named);
  if (symbol === undefined)
    throw new Error(`${part}: no component in its meta`);
  return checker.getAliasedSymbol(symbol);
}

/** The states the meta names: the values its list can hold, in one order. */
function states(part: string): string[] {
  const named = assigned(part, "states");
  if (named === undefined) throw new Error(`${part}: no states in its meta`);
  const member = checker.getIndexTypeOfType(
    checker.getTypeAtLocation(named),
    ts.IndexKind.Number,
  );
  const values = member?.isUnion() ? member.types : [member];
  return values
    .map((value) => {
      if (value?.isStringLiteral() !== true) {
        throw new Error(`${part}: a state unread`);
      }
      return value.value;
    })
    .sort();
}

/** The accessibility findings the stories excuse. */
function excused(part: string): number {
  const known = assigned(part, "known");
  return known !== undefined && ts.isArrayLiteralExpression(known)
    ? known.elements.length
    : 0;
}

/** A prop's type in the words of its source, so an alias keeps its name. */
function written(prop: ts.Symbol, at: ts.Declaration): string {
  // A union of literals is said in full: the alias alone would hide the values.
  const type = checker.getNonNullableType(
    checker.getTypeOfSymbolAtLocation(prop, at),
  );
  if (type.isUnion() && type.types.every((t) => t.isStringLiteral())) {
    return type.types.map((t) => checker.typeToString(t)).join(" | ");
  }
  const [declaration] = prop.getDeclarations() ?? [];
  if (
    declaration !== undefined &&
    ts.isPropertySignature(declaration) &&
    declaration.type !== undefined
  ) {
    return declaration.type.getText().replaceAll(/\s+/g, " ");
  }
  return checker.typeToString(
    checker.getTypeOfSymbolAtLocation(prop, at),
    undefined,
    ts.TypeFormatFlags.NoTruncation,
  );
}

/** Each prop with its type, "?" after a name that may be left out. */
function props(of: ts.Symbol, at: ts.Declaration): Record<string, string> {
  const [signature] = checker.getTypeOfSymbol(of).getCallSignatures();
  const [first] = signature?.getParameters() ?? [];
  if (first === undefined) return {};
  const type = checker.getTypeOfSymbolAtLocation(first, at);
  const members = type.isUnion() ? type.types : [type];
  const seen = new Map<string, { types: Set<string>; in: number }>();
  for (const member of members) {
    for (const prop of checker.getPropertiesOfType(member)) {
      const entry = seen.get(prop.name) ?? { types: new Set<string>(), in: 0 };
      const optional = (prop.flags & ts.SymbolFlags.Optional) !== 0;
      entry.types.add(written(prop, at));
      if (!optional) entry.in += 1;
      seen.set(prop.name, entry);
    }
  }
  return Object.fromEntries(
    [...seen]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([name, { types, in: required }]) => [
        required === members.length ? name : `${name}?`,
        [...types].sort().join(" | "),
      ]),
  );
}

/** The libraries the part's own file imports. */
function stack(source: ts.SourceFile): string[] {
  return source.statements
    .filter(ts.isImportDeclaration)
    .map((i) =>
      ts.isStringLiteral(i.moduleSpecifier) ? i.moduleSpecifier.text : "",
    )
    .filter((from) => !from.startsWith("."))
    .sort();
}

function row(part: string): object {
  const symbol = component(part);
  const [at] = symbol.getDeclarations() ?? [];
  if (at === undefined) throw new Error(`${part}: its component is nowhere`);
  return {
    part,
    component: symbol.name,
    file: `${basename(dirname(at.getSourceFile().fileName))}/${basename(at.getSourceFile().fileName)}`,
    stack: [...new Set(stack(at.getSourceFile()))],
    states: states(part),
    props: props(symbol, at),
    accessibility: { excused: excused(part) },
  };
}

test("the catalogue's data is what the sources say", () => {
  expect(names.length).toBeGreaterThan(0);
  expect(JSON.parse(readFileSync(data, "utf8"))).toEqual(names.map(row));
});
