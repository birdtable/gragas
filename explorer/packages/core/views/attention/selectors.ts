// The attention view's selectors: which rules need a person now, and
// why, in seven kinds. They read the page's rows and the day the caller gives
// (S55: gragas keeps no timer, so the view reads the clock once and hands the
// day down), and nothing else (web.structure.5). Three facts no row holds yet
// still come from the bundle, each through a function that takes only its own
// field: the open conflicts, and each rule's zero-by and shipped trials. "High override rate" needs two batches of reports, which the
// page never carries, so that kind is always absent and the view says so.
import type { BundleDocument } from "@gragas/contract";
import type * as z from "zod";
import type { DataState, RowsDocumentValue } from "../../data/index.ts";
import { groupById } from "../../selectors/by-id.ts";
import { joinedRegion } from "../../selectors/regions.ts";
import { dashable, type Dashable } from "../../messages/index.ts";

type Bundle = z.output<typeof BundleDocument>;
type Rows = RowsDocumentValue["rows"];

/** What the view still reads from the bundle: what no row holds yet. */
export type Kept = Pick<Bundle, "conflicts" | "rules">;

/** What the region draws: the page's rows, and what no row holds yet. */
export interface AttentionData {
  readonly rows: Rows;
  readonly kept: Kept;
}

/** The rows' region, joined with what the view still takes from the bundle. */
export function attentionRegion(
  rows: DataState<RowsDocumentValue>,
  bundle: DataState<Bundle>,
): DataState<AttentionData> {
  return joinedRegion(rows, bundle, (read, kept) => ({ rows: read, kept }));
}

/** The seven kinds, in the order the page groups them. */
export const attentionKinds = [
  "unproven",
  "missing",
  "overdue",
  "past-zero-by",
  "trial-overrun",
  "blocked",
  "override-rate",
] as const;
export type AttentionKind = (typeof attentionKinds)[number];

/** What a rule in the "missing" kind lacks. */
export type Missing = "pair" | "source" | "decision";

export interface Filters {
  readonly kind?: AttentionKind | undefined;
}

export interface AttentionItem {
  readonly rule: string;
  readonly kind: AttentionKind;
  readonly status: string;
  /** The date the item turns on: review-by, zero-by; a dash for the others. */
  readonly date: Dashable<string>;
  /** Who answers for the rule; a dash with its reason when nobody does. */
  readonly owners: Dashable<readonly string[]>;
  /** For "missing": what the rule lacks, in the order pair, source, decision. */
  readonly missing: readonly Missing[];
  /** For "trial-overrun": releases shipped in trial against the window. */
  readonly trial: { readonly shipped: number; readonly allowed: number } | null;
}

export interface AttentionGroup {
  readonly kind: AttentionKind;
  readonly items: readonly AttentionItem[];
  /** The kind cannot be computed from the page (override rate). */
  readonly needsBatches: boolean;
}

export interface OpenConflict {
  readonly rule: Dashable<string>;
  readonly entity: string;
  readonly message: string;
  readonly fix: Dashable<string>;
}

export interface AttentionView {
  /** The day the dates were judged against (`YYYY-MM-DD`). */
  readonly today: string;
  /** One group per kind, in order, a kind with no item kept with `items: []`. */
  readonly groups: readonly AttentionGroup[];
  /** The groups the filter leaves. */
  readonly shownGroups: readonly AttentionGroup[];
  /** Rules with at least one item; a rule counts once. */
  readonly ruleCount: number;
  readonly itemCount: number;
  /** Every live rule is proposed, so the whole book is listed (S13). */
  readonly allProposed: boolean;
  readonly conflicts: readonly OpenConflict[];
}

const isLive = (status: string): boolean => status !== "retired";

/** One live or retired rule with what the items turn on. */
interface Rule {
  readonly id: string;
  readonly strength: string;
  readonly status: string;
  readonly standing: string;
  readonly marks: readonly string[];
  readonly owners: readonly string[];
  readonly reviewBy: string | null;
  readonly zeroBy: string | null;
  readonly shipped: number;
  readonly paired: boolean;
  readonly bound: boolean;
  readonly sourced: boolean;
  readonly settled: boolean;
}

/** Each rule's zero-by and shipped trials, which no row holds yet. */
function datedRules(
  rules: Bundle["rules"],
): ReadonlyMap<string, Readonly<{ zeroBy: string | null; shipped: number }>> {
  return new Map(
    rules.map((r) => [
      r.id,
      { zeroBy: r.zero_by, shipped: r.trial_shipped.length },
    ]),
  );
}

function rulesOf(rows: Rows, kept: Bundle["rules"]): readonly Rule[] {
  const byRule = <T extends { readonly id: string }>(set: readonly T[]) => {
    const groups = groupById(set, (row) => row.id);
    return (id: string): readonly T[] => groups.get(id) ?? [];
  };
  const marks = byRule(rows.marks);
  const owners = byRule(rows["rule-owners"]);
  const reviews = byRule(rows["rule-reviews"]);
  const pairs = byRule(rows["rule-pairs"]);
  const bindings = byRule(rows["rule-bindings"]);
  const sources = byRule(rows["rule-sources"]);
  const settled = byRule(rows["rule-settled"]);
  const dated = datedRules(kept);
  return rows.rules.map(({ id, strength, status, standing }) => ({
    id,
    strength,
    status,
    standing,
    marks: marks(id).map((m) => m.mark),
    owners: owners(id).map((o) => o.owner),
    reviewBy: reviews(id)[0]?.review_by ?? null,
    zeroBy: dated.get(id)?.zeroBy ?? null,
    shipped: dated.get(id)?.shipped ?? 0,
    paired: pairs(id).length > 0,
    bound: bindings(id).length > 0,
    sourced: sources(id).length > 0,
    settled: settled(id).length > 0,
  }));
}

function blank(
  rule: Rule,
  kind: AttentionKind,
  date: string | null,
): AttentionItem {
  return {
    rule: rule.id,
    kind,
    status: rule.status,
    date: dashable(date, "absent.none-recorded"),
    owners: dashable(
      rule.owners.length === 0 ? null : rule.owners,
      "absent.none-recorded",
    ),
    missing: [],
    trial: null,
  };
}

function missingOf(rule: Rule, wantsDecision: boolean): readonly Missing[] {
  const out: Missing[] = [];
  // A may needs a pair only once it is bound (S24).
  if (!rule.paired && (rule.strength !== "may" || rule.bound)) {
    out.push("pair");
  }
  if (!rule.sourced) out.push("source");
  if (wantsDecision && !rule.settled) out.push("decision");
  return out;
}

function openConflicts(
  conflicts: Bundle["conflicts"],
): readonly OpenConflict[] {
  return conflicts
    .filter((c) => c.kind === "conflict")
    .map((c) => ({
      rule: dashable(c.rule, "absent.none-recorded"),
      entity: c.entity,
      message: c.message,
      fix: dashable(c.fix === "" ? null : c.fix, "absent.none-recorded"),
    }));
}

function itemsOf(
  rules: readonly Rule[],
  governance: Rows["rulebook"][number] | undefined,
  today: string,
): readonly AttentionItem[] {
  const wantsDecision = governance?.decision_required === true;
  const out: AttentionItem[] = [];
  for (const rule of rules.filter((r) => isLive(r.status))) {
    if (rule.marks.includes("unproven")) {
      out.push(blank(rule, "unproven", null));
    }
    const missing = missingOf(rule, wantsDecision);
    if (missing.length > 0)
      out.push({ ...blank(rule, "missing", null), missing });
    if (
      rule.status === "active" &&
      rule.reviewBy !== null &&
      rule.reviewBy < today
    ) {
      out.push(blank(rule, "overdue", rule.reviewBy));
    }
    if (
      rule.standing === "planned" &&
      rule.zeroBy !== null &&
      rule.zeroBy < today
    ) {
      out.push(blank(rule, "past-zero-by", rule.zeroBy));
    }
    if (
      rule.status === "trial" &&
      governance !== undefined &&
      rule.shipped >= governance.trial_releases
    ) {
      out.push({
        ...blank(rule, "trial-overrun", null),
        trial: { shipped: rule.shipped, allowed: governance.trial_releases },
      });
    }
    if (rule.marks.includes("blocked")) out.push(blank(rule, "blocked", null));
  }
  return out;
}

/** The rules that need a person on `today`, grouped by why, and the open conflicts. */
export function attentionView(
  rows: Rows,
  kept: Kept,
  today: string,
  filters: Filters = {},
): AttentionView {
  const rules = rulesOf(rows, kept.rules);
  const items = itemsOf(rules, rows.rulebook[0], today);
  const groups = attentionKinds.map((kind): AttentionGroup => ({
    kind,
    items: items
      .filter((i) => i.kind === kind)
      .sort((a, b) => a.rule.localeCompare(b.rule)),
    needsBatches: kind === "override-rate",
  }));
  const live = rules.filter((r) => isLive(r.status));
  return {
    today,
    groups,
    shownGroups: groups.filter(
      (g) => filters.kind === undefined || g.kind === filters.kind,
    ),
    ruleCount: new Set(items.map((i) => i.rule)).size,
    itemCount: items.length,
    allProposed: live.length > 0 && live.every((r) => r.status === "proposed"),
    conflicts: openConflicts(kept.conflicts),
  };
}
