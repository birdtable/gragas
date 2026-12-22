// The pure selectors, in node, and the ban on joining by array position.
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { indexById, joinById, shown } from "../index.ts";

describe("indexById and joinById", () => {
  const rows = [
    { id: "a", n: 1 },
    { id: "b", n: 2 },
    { id: "a", n: 3 },
  ];

  it("index by id, keep the first of a repeated id and name the repeat", () => {
    const index = indexById(rows, (row) => row.id);
    expect(index.byId.get("a")?.n).toBe(1);
    expect(index.duplicates).toEqual(["a"]);
  });

  it("join by id whatever the order, and give undefined for no match", () => {
    const right = indexById(
      [
        { id: "b", w: "x" },
        { id: "a", w: "y" },
      ],
      (r) => r.id,
    );
    const joined = joinById(rows.slice(0, 2), (row) => row.id, right.byId);
    expect(joined.map((j) => j.match?.w)).toEqual(["y", "x"]);
    expect(
      joinById([{ id: "z" }], (row) => row.id, right.byId)[0]?.match,
    ).toBeUndefined();
  });
});

describe("a value nobody read", () => {
  it("shows a dash with its reason", () => {
    expect(shown(null, "no run yet")).toEqual({
      kind: "dash",
      reason: "no run yet",
    });
    expect(shown(0, "no run yet")).toEqual({ kind: "value", value: 0 });
  });
});

// Joins are by id: a selector that indexes by a counter, or reads a
// callback's position argument, is joining by position.
const positional: RegExp[] = [
  /\[\s*(?:i|j|k|n|idx|index|pos)\s*\]/,
  /\(\s*[\w$]+\s*,\s*(?:i|j|k|idx|index|pos)\s*\)\s*=>/,
  /\.entries\(\)/,
  /\bfor\s*\(\s*(?:let|var)\s+\w+\s*=\s*0/,
];

function positionalIn(source: string): string[] {
  return positional.filter((p) => p.test(source)).map(String);
}

describe("no selector joins by array position", () => {
  const folder = fileURLToPath(new URL("../selectors/", import.meta.url));
  const files = readdirSync(folder).filter((name) => name.endsWith(".ts"));

  it("reads the selectors folder", () => {
    expect(files).toContain("by-id.ts");
  });

  it.each(files)("%s names no position", (name) => {
    expect(positionalIn(readFileSync(folder + name, "utf8"))).toEqual([]);
  });

  it("sees each planted position join", () => {
    const plants = [
      "const out = left.map((l, i) => ({ l, r: right[i] }));",
      "for (let i = 0; i < left.length; i++) use(right[i]);",
      "for (const [i, row] of left.entries()) use(row);",
      "left.forEach((l, index) => use(right[index]));",
    ];
    expect(plants.map((plant) => positionalIn(plant).length > 0)).toEqual([
      true,
      true,
      true,
      true,
    ]);
  });
});
