// The platform comes first (web.parts.1): a role is not written where a native
// element does the same job. The roles below each have such an element; the ones
// left out (status, group, img, the table's roles, alert, note) have none that
// is announced and drawn the same.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { expect, test } from "vitest";

const root = fileURLToPath(new URL("../packages/", import.meta.url));

const native = new Map([
  ["article", "article"],
  ["banner", "header"],
  ["button", "button"],
  ["checkbox", "input"],
  ["complementary", "aside"],
  ["contentinfo", "footer"],
  ["dialog", "dialog"],
  ["form", "form"],
  ["heading", "h1 to h6"],
  ["link", "a"],
  ["list", "ul or ol"],
  ["listitem", "li"],
  ["main", "main"],
  ["meter", "meter"],
  ["navigation", "nav"],
  ["progressbar", "progress"],
  ["radio", "input"],
  ["searchbox", "input"],
  ["separator", "hr"],
  ["slider", "input"],
  ["spinbutton", "input"],
  ["textbox", "input or textarea"],
]);

/** Every role written on a native element of one source that has an element. */
function faults(name: string, text: string): string[] {
  const found: string[] = [];
  const literals = (node: ts.Node, tag: string): void => {
    if (ts.isStringLiteralLike(node)) {
      const element = native.get(node.text);
      if (element !== undefined) {
        found.push(`${name}: <${tag} role="${node.text}">, use ${element}`);
      }
    }
    ts.forEachChild(node, (child) => literals(child, tag));
  };
  const walk = (node: ts.Node): void => {
    if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) {
      const tag = node.tagName.getText();
      for (const attribute of node.attributes.properties) {
        // A capital is a component of ours, whose prop may mean something else.
        if (
          /^[a-z]/.test(tag) &&
          ts.isJsxAttribute(attribute) &&
          attribute.name.getText() === "role" &&
          attribute.initializer
        ) {
          literals(attribute.initializer, tag);
        }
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

const sources = ["core/", "standalone/src/"].flatMap((folder) =>
  readdirSync(`${root}${folder}`, { recursive: true, encoding: "utf8" })
    .filter((file) => file.endsWith(".tsx"))
    .filter((file) => !/\.(test|stories)\.tsx$/.test(file))
    .filter((file) => !file.includes("node_modules"))
    .map((file) => `${folder}${file}`),
);

test("no role is written where a native element does the job", () => {
  expect(sources.length).toBeGreaterThan(30);
  expect(
    sources.flatMap((file) =>
      faults(file, readFileSync(`${root}${file}`, "utf8")),
    ),
  ).toEqual([]);
});

test("a written role with an element is named, the others are not", () => {
  const planted = [
    'export const a = <div role="button" />;',
    'export const b = <div role={open ? "navigation" : undefined} />;',
    'export const c = <p role="status" />;',
    'export const d = <Box role="list" />;',
  ].join("\n");
  expect(faults("plant.tsx", planted)).toEqual([
    'plant.tsx: <div role="button">, use button',
    'plant.tsx: <div role="navigation">, use nav',
  ]);
});
