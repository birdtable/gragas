// A shape built by hand in three files wants a part (web.parts.13). A shape is a
// native element with behaviour a reader hears: its tag, its role and the names
// of its aria attributes. Classes, ids and test hooks make no shape. The shapes
// built that often today are listed here exactly, so the list only shrinks and a
// new one is red.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { expect, test } from "vitest";

const root = fileURLToPath(new URL("../packages/", import.meta.url));
const enough = 3;

/** Built by hand in three files or more, and still to be made a part. */
const known = [
  "div aria-label role=group",
  "nav aria-label",
  "p role=note",
  "p role=status",
  "section aria-label",
  "section aria-labelledby",
  "span aria-current",
  "span aria-hidden",
  "ul aria-label",
];

function shapes(name: string, text: string): Set<string> {
  const found = new Set<string>();
  const walk = (node: ts.Node): void => {
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
      const tag = node.tagName.getText();
      const said = node.attributes.properties
        .filter(ts.isJsxAttribute)
        .flatMap((attribute) => {
          const key = attribute.name.getText();
          if (key.startsWith("aria-")) {
            return [key];
          }
          const value = attribute.initializer;
          return key === "role" && value && ts.isStringLiteral(value)
            ? [`role=${value.text}`]
            : [];
        })
        .sort();
      // A capital is a component of ours, which is already a part.
      if (/^[a-z]/.test(tag) && said.length > 0) {
        found.add([tag, ...said].join(" "));
      }
    }
    ts.forEachChild(node, walk);
  };
  walk(
    ts.createSourceFile(
      name,
      text,
      ts.ScriptTarget.ESNext,
      true,
      ts.ScriptKind.TSX,
    ),
  );
  return found;
}

function repeated(files: ReadonlyMap<string, string>): string[] {
  const count = new Map<string, number>();
  for (const [name, text] of files) {
    for (const shape of shapes(name, text)) {
      count.set(shape, (count.get(shape) ?? 0) + 1);
    }
  }
  return [...count]
    .filter(([, files]) => files >= enough)
    .map(([shape]) => shape)
    .sort();
}

const sources = new Map(
  ["core/", "standalone/src/"].flatMap((folder) =>
    readdirSync(`${root}${folder}`, { recursive: true, encoding: "utf8" })
      .filter((file) => file.endsWith(".tsx"))
      .filter((file) => !/\.(test|stories)\.tsx$/.test(file))
      .filter((file) => !file.includes("node_modules"))
      .map((file): [string, string] => [
        `${folder}${file}`,
        readFileSync(`${root}${folder}${file}`, "utf8"),
      ]),
  ),
);

test("no new shape is built by hand in three files", () => {
  expect(sources.size).toBeGreaterThan(30);
  expect(repeated(sources)).toEqual(known);
});

test("a third hand-built copy is named, a second and a part's use are not", () => {
  const copy = '<div role="alert" className="a" />';
  const planted = new Map([
    ["a.tsx", `export const a = ${copy};`],
    ["b.tsx", `export const b = ${copy};`],
    ["c.tsx", 'export const c = <Box role="alert" />;'],
  ]);
  expect(repeated(planted)).toEqual([]);
  planted.set("d.tsx", 'export const d = <div role="alert" />;');
  expect(repeated(planted)).toEqual(["div role=alert"]);
});
