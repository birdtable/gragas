// A test file that drives the project's lint config builds one linter and
// shares it (ts.cycle.7): each new one loads the whole config again.
// Holds ts.cycle.7.
import { globSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("..", import.meta.url));

/** A constant of the file's top level, or its top-level setup: each runs once. */
const once = [
  /^const \w+ = new ESLint\(/m,
  /^beforeAll\((?:(?!^\}\);)[^])*?new ESLint\(/m,
];

/** Whether a file builds a second linter, or one where it runs again. */
function builtAgain(source: string): boolean {
  const made = source.match(/\bnew ESLint\s*\(/g)?.length ?? 0;
  if (made === 0) return false;
  return made > 1 || !once.some((where) => where.test(source));
}

const files = globSync("{test,packages/*/test,browser}/**/*.{ts,tsx}", {
  cwd: root,
}).filter((path) => !path.endsWith("lint-once.test.ts"));

describe("the linter a test drives", () => {
  it("is built once in each file", () => {
    const read = (path: string): string =>
      readFileSync(`${root}${path}`, "utf8");
    expect(files.some((path) => read(path).includes("new ESLint("))).toBe(true);
    expect(files.filter((path) => builtAgain(read(path)))).toEqual([]);
  });

  it.each([
    "async function lint() {\n  const eslint = new ESLint({});\n}",
    "const a = new ESLint({});\nconst b = new ESLint({});",
    "it('x', async () => {\n  await new ESLint().lintFiles([]);\n});",
    "beforeAll(() => {\n  ready();\n});\nit('x', () => {\n  new ESLint();\n});",
  ])("is refused when built again in %s", (source) => {
    expect(builtAgain(source)).toBe(true);
  });

  it.each([
    "const eslint = new ESLint({ cwd });",
    "beforeAll(() => {\n  eslint = new ESLint({ cwd });\n});",
  ])("is taken when built once in %s", (source) => {
    expect(builtAgain(source)).toBe(false);
  });
});
