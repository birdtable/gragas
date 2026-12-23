// What a shared part may lean on (web.parts.15): React, the headless library it
// is built on, and our own modules, never an app-level library; and no name of
// the program's own tables written inside it, so a standing, a status, a mark or
// an observation reaches a part from its caller. The words a part says by
// default are the message module's, which this does not judge.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import {
  marks,
  observations,
  standings,
  statuses,
} from "../packages/tokens/src/index.ts";
import ts from "typescript";
import { expect, test } from "vitest";

const root = fileURLToPath(new URL("../packages/core/parts/", import.meta.url));

/** The libraries a part may import; a relative path is the workspace's own. */
const allowed = /^(\.|react$|react\/|react-dom$|@base-ui\/react\/)/;
/** The program's own tables: a part takes their types and nothing else. */
const tables = "@gragas/tokens";
const domain = new Set<string>([
  ...standings.map((s) => s.standing),
  ...statuses.map((s) => s.status),
  ...marks.map((m) => m.mark),
  ...observations.map((o) => o.observation),
]);

/** The module a node loads and whether it takes types alone, when it loads one:
 * an import, an `export ... from`, or a call of `import()`. */
function loaded(
  node: ts.Node,
): Readonly<{ from: string; typed: boolean }> | undefined {
  if (ts.isImportDeclaration(node)) {
    return ts.isStringLiteral(node.moduleSpecifier)
      ? {
          from: node.moduleSpecifier.text,
          typed: node.importClause?.phaseModifier === ts.SyntaxKind.TypeKeyword,
        }
      : undefined;
  }
  if (ts.isExportDeclaration(node)) {
    const from = node.moduleSpecifier;
    return from !== undefined && ts.isStringLiteral(from)
      ? { from: from.text, typed: node.isTypeOnly }
      : undefined;
  }
  if (
    ts.isCallExpression(node) &&
    node.expression.kind === ts.SyntaxKind.ImportKeyword
  ) {
    const [path] = node.arguments;
    return {
      from:
        path !== undefined && ts.isStringLiteralLike(path)
          ? path.text
          : "a computed path",
      typed: false,
    };
  }
  return undefined;
}

/** What one part's source leans on that it may not. */
function faults(name: string, text: string): string[] {
  const found: string[] = [];
  const walk = (node: ts.Node): void => {
    const load = loaded(node);
    if (load !== undefined) {
      const { from, typed } = load;
      if (!(from === tables ? typed : allowed.test(from))) {
        found.push(`${name} imports ${from}`);
      }
      return;
    }
    if (ts.isStringLiteralLike(node) && domain.has(node.text)) {
      found.push(`${name} writes "${node.text}"`);
    }
    ts.forEachChild(node, walk);
  };
  walk(ts.createSourceFile(name, text, ts.ScriptTarget.ESNext, true));
  return found;
}

const sources = readdirSync(root, { recursive: true, encoding: "utf8" })
  .filter((file) => /\.tsx?$/.test(file))
  .filter((file) => !/\.(test|stories)\.tsx?$/.test(file))
  // The registry imports every story file, and is no part.
  .filter((file) => file !== "catalogue.ts");

test("no part leans on an app-level library or writes a name of the program's", () => {
  expect(sources.length).toBeGreaterThan(20);
  expect(
    sources.flatMap((file) =>
      faults(file, readFileSync(`${root}${file}`, "utf8")),
    ),
  ).toEqual([]);
});

test("a library, a table read and a written standing are each named", () => {
  const planted = [
    'import { useQuery } from "@tanstack/react-query";',
    'import { standings } from "@gragas/tokens";',
    'import type { Mark } from "@gragas/tokens";',
    'export const x = "enforced";',
    'export { useStore } from "zustand";',
    'export * from "@gragas/tokens";',
    'export type { Status } from "@gragas/tokens";',
    'const lazy = () => import("swr");',
    "const any = (path: string) => import(path);",
  ].join("\n");
  expect(faults("plant.tsx", planted)).toEqual([
    "plant.tsx imports @tanstack/react-query",
    "plant.tsx imports @gragas/tokens",
    'plant.tsx writes "enforced"',
    "plant.tsx imports zustand",
    "plant.tsx imports @gragas/tokens",
    "plant.tsx imports swr",
    "plant.tsx imports a computed path",
  ]);
});
