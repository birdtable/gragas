// The product's config files hold data alone (web.content.12): literals and
// names taken from one another, no logic and no markup.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";
import * as z from "zod";

/** The words, the symbols, the tokens and the two policies. */
const config = [
  "packages/core/messages/defaults.ts",
  "packages/core/messages/product.ts",
  "packages/core/messages/symbols.ts",
  "packages/core/data/policy.ts",
  "packages/tokens/src/status.ts",
  "packages/tokens/src/policy.ts",
  "packages/tokens/tokens.json",
];

const markup = /<\/?[a-z][^<>]*>/i;

// What may stand where a value stands. A call, a function, a condition, an
// operator or a spread is logic.
function logicIn(node: ts.Expression, names: ReadonlySet<string>): string[] {
  const inside = (child: ts.Expression): string[] => logicIn(child, names);
  if (ts.isAsExpression(node) || ts.isSatisfiesExpression(node))
    return inside(node.expression);
  if (ts.isStringLiteralLike(node))
    return markup.test(node.text) ? [`markup: ${node.text}`] : [];
  if (
    ts.isNumericLiteral(node) ||
    node.kind === ts.SyntaxKind.TrueKeyword ||
    node.kind === ts.SyntaxKind.FalseKeyword ||
    node.kind === ts.SyntaxKind.NullKeyword
  )
    return [];
  if (ts.isIdentifier(node))
    return names.has(node.text) || node.text === "Infinity"
      ? []
      : [`a name from elsewhere: ${node.text}`];
  if (ts.isTemplateExpression(node))
    return [
      ...(markup.test(node.getText()) ? [`markup: ${node.getText()}`] : []),
      ...node.templateSpans.flatMap((span) => inside(span.expression)),
    ];
  if (ts.isArrayLiteralExpression(node)) return node.elements.flatMap(inside);
  if (ts.isObjectLiteralExpression(node))
    return node.properties.flatMap((property) =>
      ts.isPropertyAssignment(property) &&
      !ts.isComputedPropertyName(property.name)
        ? inside(property.initializer)
        : [`logic: ${property.getText()}`],
    );
  return [`logic: ${node.getText()}`];
}

const fromConfig = /^\.\/(product|symbols)\.ts$/;

/** What a file holds beside data. */
function beyondData(path: string, text: string): string[] {
  const file = ts.createSourceFile(path, text, ts.ScriptTarget.Latest, true);
  const names = new Set<string>();
  return file.statements.flatMap((statement) => {
    if (
      ts.isTypeAliasDeclaration(statement) ||
      ts.isInterfaceDeclaration(statement)
    )
      return [];
    if (
      ts.isImportDeclaration(statement) &&
      ts.isStringLiteral(statement.moduleSpecifier) &&
      fromConfig.test(statement.moduleSpecifier.text)
    ) {
      const bound = statement.importClause?.namedBindings;
      if (bound !== undefined && ts.isNamedImports(bound))
        for (const element of bound.elements) names.add(element.name.text);
      return [];
    }
    if (
      ts.isVariableStatement(statement) &&
      (statement.declarationList.flags & ts.NodeFlags.Const) !== 0
    )
      return statement.declarationList.declarations.flatMap((declared) => {
        const found =
          declared.initializer === undefined
            ? [`no value: ${declared.getText()}`]
            : logicIn(declared.initializer, names);
        names.add(declared.name.getText());
        return found;
      });
    return [`logic: ${statement.getText()}`];
  });
}

/** Every string of a JSON document that holds markup; its form is data. */
function markupIn(value: z.core.util.JSONType): string[] {
  if (typeof value === "string")
    return markup.test(value) ? [`markup: ${value}`] : [];
  if (typeof value !== "object" || value === null) return [];
  return Object.entries(value).flatMap(([key, held]) => [
    ...markupIn(key),
    ...markupIn(held),
  ]);
}

const read = (path: string): string =>
  readFileSync(fileURLToPath(new URL(`../${path}`, import.meta.url)), "utf8");

describe("a config file holds data alone (web.content.12)", () => {
  it.each(config)("%s", (path) => {
    const text = read(path);
    expect(
      path.endsWith(".json")
        ? markupIn(z.json().parse(JSON.parse(text)))
        : beyondData(path, text),
    ).toEqual([]);
  });

  it.each([
    'export const a = { b: (n: number) => n + "s" };',
    "export const a = { b: () => 1 };",
    "export const a = { b() { return 1; } };",
    "export function a() { return 1; }",
    'export const a = ["x"].join("");',
    "export const a = 1 > 0 ? 1 : 2;",
    "export const a = { ...b };",
    "export const a = process;",
    "export let a = 1;",
    'import { b } from "../formatter/index.ts";',
    'export const a = "<b>bold</b>";',
    "export const a = `<br />`;",
  ])("a plant is red: %s", (text) => {
    expect(beyondData("plant.ts", text)).not.toEqual([]);
  });

  it("finds markup in a document's values and keys", () => {
    expect(markupIn({ a: ["<i>x</i>"], "<b>": 1 })).toHaveLength(2);
  });

  it("passes data taken from a config file", () => {
    const text = `import { product } from "./product.ts";
export const a = { title: \`\${product}\`, keys: [product, 0] } as const;`;
    expect(beyondData("plant.ts", text)).toEqual([]);
  });
});
