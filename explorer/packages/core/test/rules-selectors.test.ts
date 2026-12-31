// The rules view's selectors and filters, in node over the fixture
// release: counts agree with the Markdown part page, the filter names are
// the spec's, and the selectors read fields and compute nothing.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  applied,
  filterNames,
  filtersSchema,
  searchNames,
  without,
} from "../views/rules/model/filters.ts";
import {
  countsFor,
  filterRules,
  groupByPart,
  layerOf,
  partOf,
  rulesOf,
} from "../views/rules/model/selectors.ts";
import { rowsOf } from "./rows.ts";

const here = (relative: string): string =>
  fileURLToPath(new URL(relative, import.meta.url));

/** The spec's filters, read from the spec's own sentence. */
function specFilters(): readonly string[] {
  const text = readFileSync(here("../../../../docs/spec.md"), "utf8");
  const found = /rules by filter: ([a-z, ]+)\)/.exec(text);
  if (found?.[1] === undefined) throw new Error("the spec names no filters");
  return found[1].split(", ");
}

/** The rule rows of a part page's table: id, strength. */
function pageRows(page: string): readonly { id: string; strength: string }[] {
  const text = readFileSync(
    here(`../../../../internal/host/assets/contract/fixture/pages/${page}.md`),
    "utf8",
  );
  return text
    .split("\n")
    .filter((line) => /^\| [a-z]+\.[a-z]+\.\d+ \|/.test(line))
    .map((line) => line.split("|").map((cell) => cell.trim()))
    .map((cells) => ({ id: cells[1] ?? "", strength: cells[3] ?? "" }));
}

describe("the filter names", () => {
  it("are the spec's, in the spec's order", () => {
    expect([...filterNames]).toEqual(specFilters());
  });

  it("go red when a filter is renamed", () => {
    const planted = filterNames.map((n) => (n === "owner" ? "maintainer" : n));
    expect(planted).not.toEqual(specFilters());
  });

  it("are the keys of the search schema, with q and the open sheet", () => {
    // `sheet` is the filter sheet's place in the address (web.states.13), not a filter.
    expect(Object.keys(filtersSchema.shape)).toEqual([...searchNames, "sheet"]);
    expect(searchNames).toEqual([...specFilters(), "q"]);
  });

  it("refuse a value out of an enum and a key the view does not name", () => {
    expect(filtersSchema.safeParse({ strength: "always" }).success).toBe(false);
    expect(filtersSchema.safeParse({ colour: "red" }).success).toBe(false);
    expect(filtersSchema.safeParse({ q: "" }).success).toBe(false);
  });

  it("list what is applied and drop one by name", () => {
    const f = filtersSchema.parse({ q: "x", part: "go", strength: "must" });
    expect(applied(f).map((a) => a.name)).toEqual(["part", "strength", "q"]);
    expect(without(f, "part")).toEqual({ q: "x", strength: "must" });
  });
});

const rowsFixture = (): ReturnType<typeof rowsOf>["rows"] => rowsOf().rows;

describe("filterRules and countsFor", () => {
  const rows = rowsFixture();
  const rules = rulesOf(rows);
  const parts = rows.parts;

  it("shows every rule under no filter", () => {
    expect(filterRules(rules, {}, parts)).toHaveLength(rules.length);
    expect(countsFor(rules, {}, parts).shown).toBe(rules.length);
  });

  it("finds a shared rule under each rulebook that holds it", () => {
    const [first, second] = rows.rules.map((r) => r.id);
    const held = rulesOf({
      ...rows,
      "rule-rulebooks": [
        { id: first ?? "", rulebook: "example" },
        { id: first ?? "", rulebook: "second" },
        { id: second ?? "", rulebook: "second" },
      ],
    });
    const of = (rulebook: string): string[] =>
      filterRules(held, { rulebook }, parts).map((r) => r.id);
    expect(of("example")).toEqual([first]);
    expect(of("second")).toEqual([first, second]);
    expect([...countsFor(held, {}, parts).facets.rulebook]).toEqual([
      ["example", 1],
      ["second", 2],
    ]);
    // one rulebook: no value, so the view draws no filter
    expect(countsFor(rules, {}, parts).facets.rulebook.size).toBe(0);
  });

  it("agrees with the Markdown page's rows for the same filter", () => {
    const paged = pageRows("go/errors");
    expect(paged.length).toBeGreaterThan(0);
    const filters = { part: "go", q: "go.errors." };
    const got = filterRules(rules, filters, parts).map((r) => r.id);
    expect(got).toEqual(paged.map((r) => r.id));
    expect(countsFor(rules, filters, parts).shown).toBe(paged.length);
    const must = filterRules(
      rules,
      { ...filters, strength: "must" as const },
      parts,
    );
    expect(must).toHaveLength(
      paged.filter((r) => r.strength === "must").length,
    );
  });

  it("counts each facet over the other filters, not its own", () => {
    const c = countsFor(rules, { part: "go" }, parts);
    const all = countsFor(rules, {}, parts);
    expect(c.shown).toBe(c.facets.part.get("go"));
    expect(c.facets.part.get("go")).toBe(all.facets.part.get("go"));
    const strengths = [...c.facets.strength.values()].reduce(
      (a, n) => a + n,
      0,
    );
    expect(strengths).toBe(c.shown);
  });

  it("keeps a value with no match in the list, as a zero", () => {
    const c = countsFor(rules, { part: "go", strength: "may" }, parts);
    expect(c.facets.part.size).toBe(
      countsFor(rules, {}, parts).facets.part.size,
    );
    expect([...c.facets.part.values()].some((n) => n === 0)).toBe(true);
  });

  it("matches a mark, a standing and a tool as the rule states them", () => {
    for (const r of filterRules(rules, { mark: "blocked" }, parts)) {
      expect(r.marks).toContain("blocked");
    }
    for (const r of filterRules(rules, { standing: "enforced" }, parts)) {
      expect(r.standing).toBe("enforced");
    }
    const tool = rules.flatMap((r) => r.tools)[0];
    if (tool === undefined) throw new Error("the fixture binds nothing");
    for (const r of filterRules(rules, { tool }, parts)) {
      expect(r.tools).toContain(tool);
    }
  });
});

describe("rulesOf, groupByPart and layerOf", () => {
  const rows = rowsFixture();
  const rules = rulesOf(rows);

  it("groups in the structure's order and loses no rule", () => {
    const groups = groupByPart(rules, rows.parts);
    expect(groups.flatMap((g) => g.rules)).toHaveLength(
      rowsOf().rows.rules.length,
    );
    const order = rows.parts.map((p) => p.slug);
    const seen = groups.map((g) => g.slug).filter((s) => order.includes(s));
    expect(seen).toEqual(order.filter((s) => seen.includes(s)));
    for (const g of groups) {
      for (const r of g.rules) expect(partOf(r, rows.parts)).toBe(g.slug);
    }
  });

  it("keeps the parts of one layer together", () => {
    const parts = [
      { slug: "base/one", name: "one", layer: "base" },
      { slug: "base/two", name: "two", layer: "base" },
      { slug: "web/one", name: "one", layer: "web" },
      { slug: "web/two", name: "two", layer: "web" },
    ];
    const [first] = rules;
    if (first === undefined) throw new Error("the fixture holds no rule");
    const spread = ["web.two", "base.two", "web.one", "base.one"].map((p) => ({
      ...first,
      id: `${p}.1`,
    }));
    expect(groupByPart(spread, parts).map((g) => g.slug)).toEqual(
      parts.map((p) => p.slug),
    );
  });

  it("joins a rule's tools by id and takes the strongest rung", () => {
    const rule = rules.find((r) => r.tools.length > 0);
    if (rule === undefined) throw new Error("the fixture binds nothing");
    const held = rows["rule-tools"].filter((x) => x.id === rule.id);
    expect(rule.tools).toEqual(held.map((x) => x.tool));
    expect(rule.tier).toBe(Math.max(...held.map((x) => x.rung)));
    expect(layerOf(rule, rows.parts)).not.toBeNull();
  });
});
