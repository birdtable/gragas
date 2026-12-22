// A rule uses a term the same way in the explorer's views and in the docs
// pages the Go side writes: both are held to one file of cases.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { termWords } from "../selectors/terms.ts";

interface Case {
  readonly case: string;
  readonly slug: string;
  readonly text: string;
  readonly used: boolean;
}

const cases: readonly Case[] = JSON.parse(
  readFileSync(
    fileURLToPath(
      new URL("../../../contract/testdata/term-uses.json", import.meta.url),
    ),
    "utf8",
  ),
);

describe("a term's slug in a rule's text", () => {
  it.each(cases)("$case", ({ slug, text, used }) => {
    expect(termWords(slug).test(text)).toBe(used);
  });
});
