// The relations view's selectors: the graph one hop around a rule,
// decision, source, binding, tool entry, part or term, built from the page's
// rows. The tools a preset or checker code names are release documents with no
// rows yet, so they alone come from the bundle. Pure, so a node test judges it. The page draws
// these nodes and edges as its own SVG and, for assistive technology, the same
// edges as a list; both come from the one `edges` below, so they cannot differ.
//
// The edges, each from the entity that says it to the entity it names:
//   cites       decision -> source, rule or tool entry it cites; rule -> source it rests on
//   covers      part -> rule whose scope names the part
//   holds       rule -> binding it holds; tool -> each of its entries
//   defined-in  binding -> the tool entry it is set in; term -> rule that uses the term
import type { BundleDocument } from "@gragas/contract";
import type * as z from "zod";
import type { RelationKind } from "../../data/index.ts";
import type { RowsDocumentValue } from "../../data/rows.gen.ts";
import { groupById } from "../../selectors/by-id.ts";

type Bundle = z.output<typeof BundleDocument>;
type Rows = RowsDocumentValue["rows"];

export type EdgeLabel = "cites" | "covers" | "holds" | "defined-in";

export interface RelationNode {
  readonly kind: RelationKind;
  readonly id: string;
  /** `kind:id`, the node's identity in `edges` and in `expanded`. */
  readonly key: string;
  readonly label: string;
  /** False when the rows name the entity but do not hold it (a parent's rule). */
  readonly known: boolean;
}

export interface RelationEdge {
  readonly from: string;
  readonly to: string;
  readonly label: EdgeLabel;
}

/** One row of the list that stands for the graph: the same edge, in words' place of lines. */
export interface RelationListRow {
  readonly from: RelationNode;
  readonly label: EdgeLabel;
  readonly to: RelationNode;
}

export interface RelationsGraph {
  readonly center: RelationNode;
  readonly nodes: readonly RelationNode[];
  readonly edges: readonly RelationEdge[];
  readonly list: readonly RelationListRow[];
  /** Neighbours of a node that the cap left out, by node key: the "N more" control. */
  readonly more: Readonly<Record<string, number>>;
}

export type RelationsResult =
  | { readonly kind: "found"; readonly graph: RelationsGraph }
  | {
      readonly kind: "missing";
      readonly entity: RelationKind;
      readonly id: string;
    };

export interface RelationsOptions {
  /** Node keys that were expanded: one more hop around each. */
  readonly expanded?: readonly string[];
  /** The most neighbours one node shows; the rest are `more`. */
  readonly cap?: number;
}

export const defaultCap = 12;

export const nodeKey = (kind: RelationKind, id: string): string =>
  `${kind}:${id}`;

interface Universe {
  readonly nodes: ReadonlyMap<string, RelationNode>;
  readonly edges: readonly RelationEdge[];
}

function wordsOf(slug: string): RegExp {
  const escaped = slug
    .replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
    .replace(/-/g, "[- ]");
  return new RegExp(`(?<![A-Za-z0-9])${escaped}(?![A-Za-z0-9])`, "i");
}

/** The tools that only a release document names: presets and checker code. */
export function releaseTools(
  bundle: Pick<Bundle, "presets" | "checker_code">,
): readonly string[] {
  return [
    ...bundle.presets.map((p) => p.tool),
    ...bundle.checker_code.map((c) => c.tool),
  ];
}

/** Every entity named and every edge between them, in the rows' order. */
function universe(rows: Rows, tools: readonly string[]): Universe {
  const nodes = new Map<string, RelationNode>();
  const edges: RelationEdge[] = [];
  const add = (
    kind: RelationKind,
    id: string,
    label: string,
    known: boolean,
  ): string => {
    const key = nodeKey(kind, id);
    const held = nodes.get(key);
    if (held === undefined || (!held.known && known)) {
      nodes.set(key, { kind, id, key, label, known });
    }
    return key;
  };
  const edge = (from: string, label: EdgeLabel, to: string): void => {
    edges.push({ from, label, to });
  };
  const rules = rows["rule-prose"];
  for (const rule of rules) add("rule", rule.id, rule.id, true);
  for (const d of rows.decisions) add("decision", d.slug, d.title, true);
  for (const s of rows.sources) add("source", s.slug, s.title, true);
  for (const p of rows.parts) add("part", p.slug, p.name, true);
  for (const term of rows.terms) add("term", term.slug, term.slug, true);
  for (const b of rows.bindings) {
    const entry = `${b.tool}/${b.entry}`;
    const binding = add("binding", `${b.id}/${entry}`, entry, true);
    const toolKey = add("tool-entry", b.tool, b.tool, true);
    const entryKey = add("tool-entry", entry, entry, true);
    edge(nodeKey("rule", b.id), "holds", binding);
    edge(binding, "defined-in", entryKey);
    if (!edges.some((e) => e.from === toolKey && e.to === entryKey)) {
      edge(toolKey, "holds", entryKey);
    }
  }
  for (const tool of tools) add("tool-entry", tool, tool, true);
  const sourcesOf = groupById(rows["rule-sources"], (r) => r.id);
  const partsOf = groupById(rows["rule-parts"], (r) => r.id);
  for (const rule of rules) {
    const from = nodeKey("rule", rule.id);
    for (const { source } of sourcesOf.get(rule.id) ?? []) {
      edge(from, "cites", add("source", source, source, false));
    }
    for (const { part } of partsOf.get(rule.id) ?? []) {
      edge(add("part", part, part, false), "covers", from);
    }
    const prose = `${rule.statement} ${rule.reasoning}`;
    for (const term of rows.terms) {
      if (wordsOf(term.slug).test(prose)) {
        edge(nodeKey("term", term.slug), "defined-in", from);
      }
    }
  }
  for (const cite of rows["decision-cites"]) {
    const from = add("decision", cite.id, cite.id, false);
    const kind =
      cite.kind === "source" || cite.kind === "rule" ? cite.kind : "tool-entry";
    edge(from, "cites", add(kind, cite.ref, cite.ref, false));
  }
  return { nodes, edges };
}

/**
 * The graph one hop around `kind` and `id`, with one more hop around each key in
 * `expanded`. A node shows at most `cap` neighbours, and says how many it left
 * out, so a part with many rules is a control and never a frozen page.
 */
export function relationsView(
  rows: Rows,
  tools: readonly string[],
  kind: RelationKind,
  id: string,
  options: RelationsOptions = {},
): RelationsResult {
  const { nodes, edges } = universe(rows, tools);
  const centerKey = nodeKey(kind, id);
  const center = nodes.get(centerKey);
  if (center === undefined) return { kind: "missing", entity: kind, id };
  const cap = options.cap ?? defaultCap;
  const shown = new Map<string, RelationNode>([[centerKey, center]]);
  const kept = new Map<string, RelationEdge>();
  const left = new Map<string, number>();
  // The first hop keeps `cap` neighbours; expanding a node lifts its cap, so the
  // "more" control shows the rest instead of finding no room left.
  const reach = (key: string, capped: boolean): void => {
    const incident = edges.filter((e) => e.from === key || e.to === key);
    const taken = incident.filter((e) => {
      const at = `${e.from}\u0000${e.label}\u0000${e.to}`;
      return kept.has(at);
    });
    const fresh = incident.filter((e) => !taken.includes(e));
    const room = capped ? Math.max(0, cap - taken.length) : fresh.length;
    for (const e of fresh.slice(0, room)) {
      kept.set(`${e.from}\u0000${e.label}\u0000${e.to}`, e);
      for (const end of [e.from, e.to]) {
        const node = nodes.get(end);
        if (node !== undefined) shown.set(end, node);
      }
    }
    if (fresh.length > room) left.set(key, fresh.length - room);
    else left.delete(key);
  };
  reach(centerKey, true);
  for (const key of options.expanded ?? []) {
    if (shown.has(key)) reach(key, false);
  }
  const keptEdges = [...kept.values()];
  const list = keptEdges.flatMap((e): RelationListRow[] => {
    const from = shown.get(e.from);
    const to = shown.get(e.to);
    return from === undefined || to === undefined
      ? []
      : [{ from, label: e.label, to }];
  });
  return {
    kind: "found",
    graph: {
      center,
      nodes: [...shown.values()],
      edges: keptEdges,
      list,
      more: Object.fromEntries(left),
    },
  };
}
