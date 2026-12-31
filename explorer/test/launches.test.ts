// A test that starts a browser itself goes through test/start-browser.ts, so
// that what Chromium writes beside its executable never lands in the pinned
// browsers folder.
import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("..", import.meta.url));
const helper = join("test", "start-browser.ts");
const starts = ["launch", "launchPersistentContext", "launchServer"];
const skipped = ["node_modules", "dist", ".vitest"];

// launches is the lines of a source that start a browser: the method read from
// an object, by a dot, by its name in brackets or by destructuring.
function launches(file: string, source: string): string[] {
  const tree = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true);
  const found: string[] = [];
  const visit = (node: ts.Node): void => {
    let name: ts.Node | undefined;
    if (ts.isPropertyAccessExpression(node)) name = node.name;
    else if (ts.isElementAccessExpression(node)) name = node.argumentExpression;
    else if (
      ts.isBindingElement(node) &&
      ts.isObjectBindingPattern(node.parent)
    )
      name = node.propertyName ?? node.name;
    if (
      name !== undefined &&
      (ts.isIdentifier(name) || ts.isStringLiteralLike(name)) &&
      starts.includes(name.text)
    ) {
      const { line } = tree.getLineAndCharacterOfPosition(name.getStart());
      found.push(`${file}:${String(line + 1)}`);
    }
    ts.forEachChild(node, visit);
  };
  visit(tree);
  return found;
}

function sources(folder: string): string[] {
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    const path = join(folder, entry.name);
    if (entry.isDirectory())
      return skipped.includes(entry.name) ? [] : sources(path);
    return /\.[cm]?[jt]sx?$/.test(entry.name) ? [path] : [];
  });
}

describe("a browser a test starts itself", () => {
  it("is started by the one helper", () => {
    const files = sources(root).map((path) => relative(root, path));
    expect(files).toContain(helper);
    const found = files
      .filter((file) => file !== helper)
      .flatMap((file) =>
        launches(file, readFileSync(join(root, file), "utf8")),
      );
    expect(found).toEqual([]);
  });

  it.each([
    "await chromium.launch();",
    "await type.launchPersistentContext(dir);",
    'await webkit["launchServer"]();',
    "const { launch } = chromium;",
    "await { chromium, webkit }[engine].launch();",
  ])("is refused: %s", (line) => {
    expect(launches("plant.test.ts", line)).toEqual(["plant.test.ts:1"]);
  });

  it("is not a launch of the file's own, nor one only written", () => {
    const source =
      'const launch = () => startBrowser(type);\nawait launch();\n// x.launch()\n"x.launch()";';
    expect(launches("plant.test.ts", source)).toEqual([]);
  });
});
