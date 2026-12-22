// The tools view's selectors: each tool with its tested and adapter versions,
// its entries and the rules that hold each, and a standing bar per tool. Pure, so a node test judges it; the page draws what
// comes back and computes no standing (web.structure.4).
//
// It reads the page's rows. The presets are still the bundle's, read by one
// function that takes only them. An entry is a tool's config line: its tool,
// its key and the kind of target it sits on. Entries a rule holds at rung 0 are
// an upstream preset adopted whole: they fold under that rule (spec S47), and
// the page lets a reader expand each fold.
import { TargetType, type BundleDocument } from "@gragas/contract";
import type * as z from "zod";
import type { RowsDocumentValue } from "../../data/index.ts";
import { dash, dashable, type Dashable } from "../../messages/index.ts";

type Bundle = z.output<typeof BundleDocument>;
type Rows = RowsDocumentValue["rows"];

export type EntryKind = Bundle["bindings"][number]["target_type"];
export type Standing = Rows["rules"][number]["standing"];

export type Grouping = "tool" | "kind";

/** What the address carries: the filters, the grouping and the open tool. */
export interface ToolsQuery {
  readonly tool?: string | undefined;
  readonly kind?: EntryKind | undefined;
  readonly group?: Grouping | undefined;
  readonly open?: string | undefined;
  /** The filter sheet, open: not a filter, so the view ignores it. */
  readonly sheet?: "filters" | undefined;
}

export interface Holder {
  readonly rule: string;
  readonly rung: number;
  /** What the binding sets, as text; a dash when it sets none. */
  readonly value: Dashable<string>;
}

export interface EntryRow {
  /** `tool/key`, the entry's id in the coverage and in a rule's own list. */
  readonly id: string;
  readonly tool: string;
  readonly key: string;
  readonly kind: EntryKind;
  readonly holders: readonly Holder[];
}

/** The entries one rule holds at rung 0: a preset adopted whole, one fold. */
export interface Fold {
  readonly rule: string;
  readonly entries: readonly EntryRow[];
}

export interface Group {
  /** The tool or the kind this group is for. */
  readonly key: string;
  readonly entries: readonly EntryRow[];
  readonly folds: readonly Fold[];
}

export interface Segment {
  readonly standing: Standing;
  readonly count: number;
}

export interface ToolRow {
  readonly tool: string;
  /** The version the release was proven on. */
  readonly version: Dashable<string>;
  /** The version of the plugin of the tool's name, as the lock resolves it. */
  readonly adapter: Dashable<string>;
  readonly entries: number;
  readonly rules: number;
  readonly standings: readonly Segment[];
}

export interface Counts {
  readonly tools: number;
  readonly entries: number;
  readonly rules: number;
}

export interface ToolsView {
  /** Every tool, whatever the filters say: they are the side panel and the filter's choices. */
  readonly tools: readonly ToolRow[];
  readonly kinds: readonly EntryKind[];
  readonly grouping: Grouping;
  readonly groups: readonly Group[];
  /** The counts of what the filters leave. */
  readonly counts: Counts;
  readonly applied: readonly {
    readonly name: string;
    readonly value: string;
  }[];
  /** The open tool's row, when the address names one there is. */
  readonly open: ToolRow | null;
}

const standingOrder = [
  "enforced",
  "reviewed",
  "planned",
  "advisory",
  "proposed",
  "retired",
] as const satisfies readonly Standing[];

// A row holds an entry's value as its JSON, "" when the binding sets none.
function text(json: string): Dashable<string> {
  const value: unknown = json === "" ? null : JSON.parse(json);
  if (value === null || value === "") return dash("absent.none-recorded");
  if (
    typeof value === "string" ||
    typeof value === "number" ||
    typeof value === "boolean"
  ) {
    return { kind: "value", value: String(value) };
  }
  // A list or a record is the rule view's to show; here it is named, not unpacked.
  return dash("absent.structured");
}

function entriesOf(bindings: Rows["rule-bindings"]): EntryRow[] {
  const byId = new Map<string, EntryRow & { holders: Holder[] }>();
  for (const b of bindings) {
    const id = `${b.tool}/${b.key}`;
    const held = byId.get(id) ?? {
      id,
      tool: b.tool,
      key: b.key,
      kind: TargetType.parse(b.kind),
      holders: [],
    };
    held.holders.push({ rule: b.id, rung: b.rung, value: text(b.value) });
    byId.set(id, held);
  }
  return [...byId.values()];
}

/** The tools the presets name: still the bundle's. */
function presetTools(presets: Bundle["presets"]): readonly string[] {
  return presets.map((p) => p.tool);
}

const kindsOf = (entries: readonly EntryRow[]): EntryKind[] =>
  [...new Set(entries.map((e) => e.kind))].sort();

function toolRows(
  rows: Rows,
  presets: readonly string[],
  entries: readonly EntryRow[],
): ToolRow[] {
  const standingOf = new Map(rows.rules.map((r) => [r.id, r.standing]));
  const tested = new Map(rows["tool-tested"].map((t) => [t.tool, t.version]));
  const locked = new Map(rows.plugins.map((p) => [p.name, p.version]));
  const names = new Set<string>([
    ...tested.keys(),
    ...presets,
    ...entries.map((e) => e.tool),
  ]);
  return [...names].sort().map((tool) => {
    const own = entries.filter((e) => e.tool === tool);
    const rules = new Set(own.flatMap((e) => e.holders.map((h) => h.rule)));
    const counts = new Map<Standing, number>();
    for (const rule of rules) {
      const standing = standingOf.get(rule);
      if (standing !== undefined) {
        counts.set(standing, (counts.get(standing) ?? 0) + 1);
      }
    }
    return {
      tool,
      version: dashable(tested.get(tool), "absent.none-recorded"),
      adapter: dashable(locked.get(tool), "absent.none-recorded"),
      entries: own.length,
      rules: rules.size,
      standings: standingOrder.flatMap((standing) => {
        const count = counts.get(standing) ?? 0;
        return count === 0 ? [] : [{ standing, count }];
      }),
    };
  });
}

function folded(entry: EntryRow): boolean {
  return entry.holders.every((h) => h.rung === 0);
}

function foldsOf(entries: readonly EntryRow[]): Fold[] {
  const byRule = new Map<string, EntryRow[]>();
  for (const entry of entries.filter(folded)) {
    for (const rule of new Set(entry.holders.map((h) => h.rule))) {
      byRule.set(rule, [...(byRule.get(rule) ?? []), entry]);
    }
  }
  return [...byRule].map(([rule, held]) => ({ rule, entries: held }));
}

/** The tools view under the filters and grouping the address carries. */
export function toolsView(
  rows: Rows,
  presets: Bundle["presets"],
  query: ToolsQuery = {},
): ToolsView {
  const all = entriesOf(rows["rule-bindings"]);
  const tools = toolRows(rows, presetTools(presets), all);
  const grouping = query.group ?? "tool";
  const inTool = (tool: string): boolean =>
    query.tool === undefined || tool === query.tool;
  const shown = all.filter(
    (e) =>
      inTool(e.tool) && (query.kind === undefined || e.kind === query.kind),
  );
  const keys =
    grouping === "tool"
      ? tools.filter((t) => inTool(t.tool)).map((t) => t.tool)
      : kindsOf(shown);
  const groups = keys.map((key): Group => {
    const own = shown.filter(
      (e) => (grouping === "tool" ? e.tool : e.kind) === key,
    );
    return {
      key,
      entries: own.filter((e) => !folded(e)),
      folds: foldsOf(own),
    };
  });
  const rules = new Set(shown.flatMap((e) => e.holders.map((h) => h.rule)));
  const present = new Set([
    ...shown.map((e) => e.tool),
    ...(grouping === "tool" ? keys : []),
  ]);
  const applied = [
    ...(query.tool === undefined ? [] : [{ name: "tool", value: query.tool }]),
    ...(query.kind === undefined ? [] : [{ name: "kind", value: query.kind }]),
  ];
  return {
    tools,
    kinds: kindsOf(all),
    grouping,
    groups,
    counts: {
      tools: present.size,
      entries: shown.length,
      rules: rules.size,
    },
    applied,
    open: tools.find((t) => t.tool === query.open) ?? null,
  };
}
