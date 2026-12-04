// Breakpoints are the three named token values (web.layout.4): every width a
// stylesheet's @media condition names is one of tokens.json's breakpoints, so a
// layout changes at the same three widths in every view and the shell. A
// condition on a pointer or on motion names no width and is not this rule's.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { extname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const root = new URL("..", import.meta.url);
const explorer = fileURLToPath(root);
const skipped = new Set(["node_modules", "dist", "coverage", ".turbo"]);

const TokensSchema = z.object({
  breakpoints: z.object({
    compact: z.string(),
    medium: z.string(),
    wide: z.string(),
  }),
});
const tokens = TokensSchema.parse(
  JSON.parse(
    readFileSync(join(explorer, "packages/tokens/tokens.json"), "utf8"),
  ),
);
const named = new Set(Object.values(tokens.breakpoints));

const strip = (s: string): string => s.replace(/\/\*[\s\S]*?\*\//g, "");

/** The widths a stylesheet's @media conditions name that are not a breakpoint token. */
export function offToken(css: string, allowed: ReadonlySet<string>): string[] {
  const off: string[] = [];
  for (const m of strip(css).matchAll(/@media([^{]*)\{/g)) {
    const prelude = m[1] ?? "";
    if (!/width/.test(prelude)) continue;
    for (const length of prelude.matchAll(/(\d*\.?\d+)(px|rem|em)\b/g)) {
      if (!allowed.has(length[0])) off.push(length[0]);
    }
  }
  return off;
}

function sheets(dir: string, out: string[] = []): string[] {
  for (const name of readdirSync(dir)) {
    if (skipped.has(name)) continue;
    const path = join(dir, name);
    if (statSync(path).isDirectory()) sheets(path, out);
    else if (extname(name) === ".css") out.push(path);
  }
  return out;
}

describe("the breakpoints", () => {
  it("are three named token values", () => {
    expect(named.size).toBe(3);
  });

  it("are the only widths a stylesheet's @media names", () => {
    const all = sheets(join(explorer, "packages"));
    expect(all.length).toBeGreaterThan(10);
    const found = all
      .map((f) => ({
        // A file URL names the file with forward slashes on every system.
        file: pathToFileURL(f).href.slice(root.href.length),
        off: offToken(readFileSync(f, "utf8"), named),
      }))
      .filter((f) => f.off.length > 0);
    expect(found).toEqual([]);
  });

  it("refuse a width that is not a token, in either syntax", () => {
    expect(offToken("@media (max-width: 480px) { a { b: c } }", named)).toEqual(
      ["480px"],
    );
    expect(offToken("@media (width < 30rem) { a { b: c } }", named)).toEqual([
      "30rem",
    ]);
    expect(
      offToken(
        `@media (max-width: ${tokens.breakpoints.compact}) { a { b: c } }`,
        named,
      ),
    ).toEqual([]);
    expect(
      offToken("@media (pointer: coarse) { a { b: 44px } }", named),
    ).toEqual([]);
  });
});
