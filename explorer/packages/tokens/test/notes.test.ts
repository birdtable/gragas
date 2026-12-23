// Each token of the token document has its meaning and a usage note
// (web.tokens.1): "notes" names it as group.name, and names nothing else.
import { readFileSync } from "node:fs";
import { expect, test } from "vitest";
import * as z from "zod";

const NoteSchema = z.strictObject({
  meaning: z.string().min(1),
  use: z.string().min(1),
});
const TokensSchema = z
  .object({ notes: z.record(z.string(), z.unknown()) })
  .catchall(z.record(z.string(), z.unknown()));
type Tokens = z.infer<typeof TokensSchema>;

const document: Tokens = TokensSchema.parse(
  JSON.parse(readFileSync(new URL("../tokens.json", import.meta.url), "utf8")),
);

/** The tokens without a full note, and the notes that name no token. */
function faults({ notes, ...groups }: Tokens): string[] {
  const tokens = Object.entries(groups).flatMap(([group, of]) =>
    Object.keys(of).map((name) => `${group}.${name}`),
  );
  return [
    ...tokens
      .filter((token) => !NoteSchema.safeParse(notes[token]).success)
      .map((token) => `${token} has no meaning and usage note`),
    ...Object.keys(notes)
      .filter((name) => !tokens.includes(name))
      .map((name) => `${name} is noted and is no token`),
  ];
}

test("every token has its meaning and a usage note", () => {
  expect(faults(document)).toEqual([]);
});

test("a token without a note, or with half of one, is named", () => {
  const planted = {
    ...document,
    radius: { ...document["radius"], huge: "2rem", half: "3rem" },
    notes: { ...document.notes, "radius.half": { meaning: "half", use: "" } },
  };
  expect(faults(planted)).toEqual([
    "radius.huge has no meaning and usage note",
    "radius.half has no meaning and usage note",
  ]);
});

test("a note of no token is named", () => {
  const planted = {
    ...document,
    notes: { ...document.notes, "radius.gone": { meaning: "a", use: "b" } },
  };
  expect(faults(planted)).toEqual(["radius.gone is noted and is no token"]);
});
