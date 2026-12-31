// The rules view's selectors: pure functions over the page's rows. They join,
// filter, count and group; they never compute a standing, a mark or a coverage
// figure, which the rows carry (web.structure.5: no document, window or
// storage).
//
// Two readings are fixed here and `find` takes the same ones:
// a rule with no kind in its scope applies to every kind, so it matches any
// `kind`; and a rule's part is the structure part whose slug, with its slashes
// as dots, leads the rule's id (the longest such slug), else the id's first
// segment.
import type { RowsDocumentValue } from "../../../data/rows.gen.ts";
import { groupById } from "../../../selectors/by-id.ts";
import {
  filterNames,
  searchNames,
  type FilterName,
  type Filters,
  type SearchName,
} from "./filters.ts";

type Rows = RowsDocumentValue["rows"];
export type Part = Rows["parts"][number];

/** One rule with what the other rows of the page say of it. */
export interface Rule {
  readonly id: string;
  readonly statement: string;
  readonly strength: string;
  readonly status: string;
  readonly standing: Rows["rules"][number]["standing"];
  readonly marks: readonly Rows["marks"][number]["mark"][];
  readonly kinds: readonly string[];
  readonly tools: readonly string[];
  /** The rung of the strongest binding, or null when nothing holds the rule. */
  readonly tier: number | null;
  /** A binding of the rule carries a remedy. */
  readonly fix: boolean;
  readonly owners: readonly string[];
  /** The rulebooks that hold the rule; none on the page of one rulebook. */
  readonly books: readonly string[];
}

/** The rules the rows name, in their order, each joined to its rows by id. */
export function rulesOf(rows: Rows): readonly Rule[] {
  const byRule = <T extends { readonly id: string }>(set: readonly T[]) => {
    const groups = groupById(set, (row) => row.id);
    return (id: string): readonly T[] => groups.get(id) ?? [];
  };
  const prose = byRule(rows["rule-prose"]);
  const marks = byRule(rows.marks);
  const kinds = byRule(rows["rule-kinds"]);
  const tools = byRule(rows["rule-tools"]);
  const owners = byRule(rows["rule-owners"]);
  const books = byRule(rows["rule-rulebooks"] ?? []);
  return rows.rules.map(({ id, strength, status, standing }) => {
    const holding = tools(id);
    return {
      id,
      statement: prose(id)[0]?.statement ?? "",
      strength,
      status,
      standing,
      marks: marks(id).map((m) => m.mark),
      kinds: kinds(id).map((k) => k.kind),
      tools: holding.map((t) => t.tool),
      tier:
        holding.length === 0 ? null : Math.max(...holding.map((t) => t.rung)),
      fix: holding.some((t) => t.fix),
      owners: owners(id).map((o) => o.owner),
      books: books(id).map((b) => b.rulebook),
    };
  });
}

const dotted = (slug: string): string => slug.replaceAll("/", ".");

/** The slug of the part a rule belongs to. */
export function partOf(rule: Rule, parts: readonly Part[]): string {
  const led = parts
    .filter((part) => rule.id.startsWith(`${dotted(part.slug)}.`))
    .sort((a, b) => b.slug.length - a.slug.length)[0];
  return led?.slug ?? rule.id.split(".")[0] ?? rule.id;
}

function valuesOf(
  rule: Rule,
  name: FilterName,
  parts: readonly Part[],
): readonly string[] {
  switch (name) {
    case "part":
      return [partOf(rule, parts)];
    case "kind":
      return rule.kinds;
    case "strength":
      return [rule.strength];
    case "standing":
      return [rule.standing];
    case "mark":
      return rule.marks;
    case "tool":
      return rule.tools;
    case "owner":
      return rule.owners;
    case "status":
      return [rule.status];
    case "rulebook":
      return rule.books;
  }
}

function holds(
  rule: Rule,
  name: FilterName,
  wanted: string,
  parts: readonly Part[],
): boolean {
  // A rule scoped to no kind applies to all of them.
  if (name === "kind" && rule.kinds.length === 0) return true;
  return valuesOf(rule, name, parts).includes(wanted);
}

function mentions(rule: Rule, text: string): boolean {
  const needle = text.toLowerCase();
  return [rule.id, rule.statement].some((field) =>
    field.toLowerCase().includes(needle),
  );
}

function matches(
  rule: Rule,
  filters: Filters,
  parts: readonly Part[],
  skip?: SearchName,
): boolean {
  for (const name of filterNames) {
    const wanted = filters[name];
    if (name === skip || wanted === undefined) continue;
    if (!holds(rule, name, wanted, parts)) return false;
  }
  const text = filters.q;
  return skip === "q" || text === undefined || mentions(rule, text);
}

/** The rules that meet every filter in force, in the rows' order. */
export function filterRules(
  rules: readonly Rule[],
  filters: Filters,
  parts: readonly Part[],
): readonly Rule[] {
  return rules.filter((rule) => matches(rule, filters, parts));
}

export interface Counts {
  /** Every rule the rows hold. */
  readonly total: number;
  /** The rules that meet every filter: "41 of 76" is shown over total. */
  readonly shown: number;
  /**
   * For each filter, how many rules each value would show were that filter
   * the only one set differently: the other filters hold. Values with none
   * are kept with a zero so the list does not move under the reader's hand.
   */
  readonly facets: Readonly<Record<FilterName, ReadonlyMap<string, number>>>;
}

function facetValues(
  name: FilterName,
  rules: readonly Rule[],
  parts: readonly Part[],
): readonly string[] {
  const seen = new Set<string>(
    name === "part" ? parts.map((part) => part.slug) : [],
  );
  for (const rule of rules) {
    for (const value of valuesOf(rule, name, parts)) seen.add(value);
  }
  return name === "part" ? [...seen] : [...seen].sort();
}

/** The live counts of the view: the match total and each facet's values. */
export function countsFor(
  rules: readonly Rule[],
  filters: Filters,
  parts: readonly Part[],
): Counts {
  const facet = (name: FilterName): ReadonlyMap<string, number> => {
    const others = rules.filter((rule) => matches(rule, filters, parts, name));
    return new Map(
      facetValues(name, rules, parts).map((value) => [
        value,
        others.filter((rule) => holds(rule, name, value, parts)).length,
      ]),
    );
  };
  return {
    total: rules.length,
    shown: filterRules(rules, filters, parts).length,
    facets: {
      part: facet("part"),
      kind: facet("kind"),
      strength: facet("strength"),
      standing: facet("standing"),
      mark: facet("mark"),
      tool: facet("tool"),
      owner: facet("owner"),
      status: facet("status"),
      rulebook: facet("rulebook"),
    },
  };
}

export interface Group {
  readonly slug: string;
  readonly name: string;
  readonly rules: readonly Rule[];
}

/** The rules grouped by part in the structure's order; a part with none is left out. */
export function groupByPart(
  rules: readonly Rule[],
  parts: readonly Part[],
): readonly Group[] {
  const bySlug = new Map<string, Rule[]>();
  for (const rule of rules) {
    const slug = partOf(rule, parts);
    bySlug.set(slug, [...(bySlug.get(slug) ?? []), rule]);
  }
  const known = parts.flatMap((part) => {
    const held = bySlug.get(part.slug);
    bySlug.delete(part.slug);
    return held === undefined
      ? []
      : [{ slug: part.slug, name: part.name, rules: held }];
  });
  const unknown = [...bySlug].map(([slug, held]) => ({
    slug,
    name: slug,
    rules: held,
  }));
  return [...known, ...unknown];
}

/** The layer the rule's part sits in, or null when the structure lacks the part. */
export function layerOf(rule: Rule, parts: readonly Part[]): string | null {
  const slug = partOf(rule, parts);
  return parts.find((part) => part.slug === slug)?.layer ?? null;
}

export { filterNames, searchNames };
