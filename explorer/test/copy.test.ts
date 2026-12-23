// Every word a reader sees comes from the message module or from data
// (web.content.1). The sources are parsed, so a single word and a notice made
// in a .ts file are seen as well as a sentence in markup.
// Holds part of web.content.1.
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const explorer = fileURLToPath(new URL("..", import.meta.url));

// Not shipped to a reader, or the message module itself: tests, stories,
// generated contract code, build settings and the build's own plugins.
const unread =
  /\.(test|stories|gen|d)\.tsx?$|\/test\/|\.fixture\.ts$|^packages\/contract\/|^packages\/core\/messages\/|\/\.storybook\/|\/vite[\w.]*\.config\.ts$|\/vitest\.config\.ts$|\/(page-plugin|embed-plugin|notices-file|folder-notices)\.ts$/;

// A literal that reads as words and is a value, not copy: the contract's own
// words, which a selector maps to a message key, and two that no page renders.
const values: Readonly<Record<string, readonly string[]>> = {
  // A time's month and a duration's unit, which the one formatter writes.
  "packages/core/formatter/index.ts": [
    "Jan",
    "Feb",
    "Mar",
    "Apr",
    "May",
    "Jun",
    "Jul",
    "Aug",
    "Sep",
    "Oct",
    "Nov",
    "Dec",
    "{} ms",
  ],
  // A load's problem, kept for a developer; the page words the failure's kind.
  "packages/core/data/load.ts": ["not JSON"],
  "packages/core/data/states.ts": ["unknown error"],
  // Each is a value of the report's contract.
  "packages/standalone/src/here/model/selectors.ts": [
    "not held",
    "not observed",
  ],
  "packages/tokens/src/status.ts": ["not run"],
  // What a link that leaves the page is given.
  "packages/core/markup/index.ts": ["noopener noreferrer"],
};

const copyNames = new Set([
  "aria-label",
  "aria-description",
  "aria-placeholder",
  "aria-roledescription",
  "aria-valuetext",
  "alt",
  "label",
  "placeholder",
  "title",
]);
const copyFields = new Set([
  "alt",
  "ariaDescription",
  "ariaLabel",
  "innerText",
  "placeholder",
  "textContent",
  "title",
]);
// Attributes whose words are names for the machine.
const machineNames = /^(className|class|rel|data-[\w-]+)$/;

const reads = (text: string): boolean =>
  /\p{L}{2,}[ ,]+\p{L}{2,}|\{\} \p{L}{2,}|\p{L}{2,} \{\}/u.test(text) ||
  /^\p{Lu}\p{Ll}+[.!?…]?$/u.test(text.trim());

const literal = (node: ts.Node): string | undefined => {
  if (ts.isStringLiteralLike(node) || ts.isJsxText(node)) return node.text;
  if (ts.isTemplateExpression(node))
    return [
      node.head.text,
      ...node.templateSpans.map((s) => s.literal.text),
    ].join("{}");
  return undefined;
};

/** The expression a value ends up as, through the branches and joins above it. */
function whole(node: ts.Node): ts.Node {
  const up = node.parent;
  const through =
    ts.isParenthesizedExpression(up) ||
    (ts.isConditionalExpression(up) && up.condition !== node) ||
    (ts.isBinaryExpression(up) &&
      [
        ts.SyntaxKind.PlusToken,
        ts.SyntaxKind.BarBarToken,
        ts.SyntaxKind.QuestionQuestionToken,
        ts.SyntaxKind.AmpersandAmpersandToken,
      ].includes(up.operatorToken.kind));
  return through ? whole(up) : node;
}

/** Whether the value is shown as it is: markup, a copy attribute or a write. */
function shown(node: ts.Node): boolean {
  if (ts.isJsxText(node)) return true;
  const value = whole(node);
  const up = value.parent;
  if (ts.isJsxAttribute(up)) return copyNames.has(up.name.getText());
  if (ts.isJsxExpression(up))
    return ts.isJsxAttribute(up.parent)
      ? copyNames.has(up.parent.name.getText())
      : true;
  if (ts.isBinaryExpression(up))
    return (
      up.operatorToken.kind === ts.SyntaxKind.EqualsToken &&
      ts.isPropertyAccessExpression(up.left) &&
      copyFields.has(up.left.name.text)
    );
  if (ts.isCallExpression(up) && ts.isPropertyAccessExpression(up.expression)) {
    const called = up.expression.name.text;
    const first = up.arguments[0];
    if (called === "createTextNode") return true;
    return (
      called === "setAttribute" &&
      first !== value &&
      first !== undefined &&
      ts.isStringLiteralLike(first) &&
      copyNames.has(first.text)
    );
  }
  return false;
}

/** Whether the literal names something and is never a reader's words. */
function named(node: ts.Node): boolean {
  const up = node.parent;
  if (
    ts.isImportDeclaration(up) ||
    ts.isExportDeclaration(up) ||
    ts.isLiteralTypeNode(up) ||
    ts.isCaseClause(up) ||
    (ts.isPropertyAssignment(up) && up.name === node) ||
    (ts.isJsxAttribute(up) && machineNames.test(up.name.getText())) ||
    (ts.isBinaryExpression(up) &&
      [
        ts.SyntaxKind.EqualsEqualsEqualsToken,
        ts.SyntaxKind.ExclamationEqualsEqualsToken,
      ].includes(up.operatorToken.kind))
  )
    return true;
  // What an error says is for whoever mends the page, not for its reader.
  for (let at = up; !ts.isSourceFile(at); at = at.parent)
    if (ts.isNewExpression(at) && at.expression.getText().endsWith("Error"))
      return true;
  return false;
}

/** The literals of a source that a reader would see as words. */
function copyIn(file: string, source: string): string[] {
  const tree = ts.createSourceFile(
    file,
    source,
    ts.ScriptTarget.Latest,
    true,
    file.endsWith(".tsx") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    const text = literal(node)?.trim();
    if (
      text !== undefined &&
      /\p{L}/u.test(text) &&
      (shown(node) || (reads(text) && !named(node)))
    )
      found.push(text);
    ts.forEachChild(node, visit);
  };
  visit(tree);
  return found;
}

const sources = execFileSync(
  "git",
  ["-C", explorer, "ls-files", "packages/*.ts", "packages/*.tsx"],
  { encoding: "utf8" },
)
  .split("\n")
  .filter((file) => file !== "" && !unread.test(file));

const inTree = new Map(
  sources.map((file) => [
    file,
    copyIn(file, readFileSync(`${explorer}/${file}`, "utf8")),
  ]),
);

describe("the words a reader sees", () => {
  it.each([
    ["one word in markup", "const a = <button>Save</button>;", "Save"],
    ["one word in a title", 'const a = <b title="Close" />;', "Close"],
    ["a lower-case label", 'const a = <b aria-label="close" />;', "close"],
    [
      "one branch of a label",
      'const a = <b aria-label={x ? "close" : y} />;',
      "close",
    ],
    ["one word as a child", 'const a = <p>{x ?? "none"}</p>;', "none"],
    ["a notice written to a node", 'node.textContent = "saved";', "saved"],
    ["a notice set as a title", 'node.setAttribute("title", "go");', "go"],
    ["a notice made of one word", 'notify("Saved");', "Saved"],
    ["a notice in a field", 'const n = { text: "Rule saved" };', "Rule saved"],
    ["a count put into words", "const n = `${count} rules`;", "{} rules"],
  ])("refuses %s", (_, source, word) => {
    expect(copyIn("plant.tsx", source)).toEqual([word]);
  });

  it("passes keys, names, comparisons and an error's own message", () => {
    const clean = [
      'import { x } from "./some file.ts";',
      'const a = <p className="gr-rule gr-target" data-part="rule card">{say("standing.enforced")}</p>;',
      'const b = kind === "edited copy";',
      "throw new LoadError(`no rule ${id} here`);",
      'const c: "not run" | "pass" = d;',
      'node.setAttribute("data-state", "on");',
    ].join("\n");
    expect(copyIn("plant.tsx", clean)).toEqual([]);
  });

  it("are written in no shipped source", () => {
    expect(sources.length).toBeGreaterThan(100);
    const bad = [...inTree].flatMap(([file, texts]) =>
      texts
        .filter((text) => !values[file]?.includes(text))
        .map((text) => `${file}: ${text}`),
    );
    expect(bad).toEqual([]);
  });

  it("lists no value its file no longer holds", () => {
    const gone = Object.entries(values).flatMap(([file, texts]) =>
      texts
        .filter((text) => !inTree.get(file)?.includes(text))
        .map((text) => `${file}: ${text}`),
    );
    expect(gone).toEqual([]);
  });
});
