// The attention view's selectors: which rules need a person now, and
// why, in seven kinds. They read the page's rows and the day the caller gives
// (S55: gragas keeps no timer, so the view reads the clock once and hands the
// day down), and nothing else (web.structure.5). "High override
// rate" needs two batches of reports, which the page never carries, so that
// kind is always absent and the view says so. No row of a conflict means none
// is open: a release is refused with one.
import type { RowsDocumentValue } from "../../../data/index.ts";
import { dayOf, dayStart } from "../../../data/index.ts";
import { groupById } from "../../../selectors/by-id.ts";
import { dashable, type Dashable } from "../../../messages/index.ts";

type Rows = RowsDocumentValue["rows"];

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
  /**
   * For "trial-overrun": the rules on trial whose releases were not counted,
   * and why. None of them is an item: an unknown count is not a count of none.
   */
  readonly uncounted: {
    readonly rules: readonly string[];
    readonly why: string;
  } | null;
}

export interface OpenConflict {
  /** The conflict's number, from 1. */
  readonly n: number;
  readonly rules: readonly string[];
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
  /** The items in the shown groups. */
  readonly shownCount: number;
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
  /** When each entry that put the rule on trial was made. */
  readonly trialTimes: readonly string[];
  readonly paired: boolean;
  readonly bound: boolean;
  readonly sourced: boolean;
  readonly settled: boolean;
}

function rulesOf(rows: Rows): readonly Rule[] {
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
  const zeroBys = byRule(rows["rule-zero-by"]);
  const trials = byRule(rows["rule-trials"]);
  const history = byRule(rows["rule-history"]);
  return rows.rules.map(({ id, strength, status, standing }) => ({
    id,
    strength,
    status,
    standing,
    marks: marks(id).map((m) => m.mark),
    owners: owners(id).map((o) => o.owner),
    reviewBy: reviews(id)[0]?.review_by ?? null,
    zeroBy: zeroBys(id)[0]?.zero_by ?? null,
    shipped: trials(id).length,
    trialTimes: history(id)
      .filter((e) => e.status_after === "trial")
      .map((e) => e.made_at),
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

/** The rows are one for each rule in a conflict: here, one for each conflict. */
function openConflicts(rows: Rows["conflicts"]): readonly OpenConflict[] {
  return [...groupById(rows, (row) => String(row.n)).values()].flatMap(
    (group) => {
      const [first] = group;
      if (first === undefined) return [];
      return [
        {
          n: first.n,
          rules: group.map((row) => row.id),
          message: first.message,
          fix: dashable(
            first.fix === "" ? null : first.fix,
            "absent.none-recorded",
          ),
        },
      ];
    },
  );
}

/** The days a trial lasts at least, as the gate counts them. */
const trialDays = 30;
const dayLength = 24 * 60 * 60 * 1000;

/**
 * Whether the earliest of a trial's entries is under its days old on `today`.
 * With no entry, or one whose time cannot be read or lies after `today`, the
 * trial is not shown to be young.
 */
function young(times: readonly string[], today: string): boolean {
  const ages = times.map((time) => {
    const day = dayOf(time);
    return day === null
      ? Number.NaN
      : (dayStart(today) - dayStart(day)) / dayLength;
  });
  return (
    ages.length > 0 &&
    ages.every((age) => age >= 0) &&
    Math.max(...ages) < trialDays
  );
}

function itemsOf(
  rules: readonly Rule[],
  governance: Rows["rulebook"][number] | undefined,
  today: string,
  trialsCounted: boolean,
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
      trialsCounted &&
      rule.status === "trial" &&
      governance !== undefined &&
      rule.shipped >= governance.trial_releases &&
      !young(rule.trialTimes, today)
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
  today: string,
  filters: Filters = {},
): AttentionView {
  const rules = rulesOf(rows);
  const unread = rows["not-checked"].find((r) => r.what === "rule-trials");
  const onTrial = rules
    .filter((r) => r.status === "trial")
    .map((r) => r.id)
    .sort((a, b) => a.localeCompare(b));
  const uncounted =
    unread === undefined || onTrial.length === 0
      ? null
      : { rules: onTrial, why: unread.why };
  const items = itemsOf(rules, rows.rulebook[0], today, unread === undefined);
  const groups = attentionKinds.map((kind): AttentionGroup => ({
    kind,
    items: items
      .filter((i) => i.kind === kind)
      .sort((a, b) => a.rule.localeCompare(b.rule)),
    needsBatches: kind === "override-rate",
    uncounted: kind === "trial-overrun" ? uncounted : null,
  }));
  const live = rules.filter((r) => isLive(r.status));
  const shownGroups = groups.filter(
    (g) => filters.kind === undefined || g.kind === filters.kind,
  );
  return {
    today,
    groups,
    shownGroups,
    shownCount: shownGroups.reduce((n, g) => n + g.items.length, 0),
    ruleCount: new Set(items.map((i) => i.rule)).size,
    itemCount: items.length,
    allProposed: live.length > 0 && live.every((r) => r.status === "proposed"),
    conflicts: openConflicts(rows.conflicts),
  };
}
