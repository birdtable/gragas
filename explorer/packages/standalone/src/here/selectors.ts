// What the here view draws from one report: the entries from drift[], the
// observation counts of spec 17.4 (the four drift kinds from drift[], as-set
// from per_rule, a dash where the report has no per_rule), the rules of each
// section as per_rule has them, and the waivers with their age.
// Pure: no document, no cache, no words.
import { parse, ReportDocument } from "@gragas/contract";
import type * as z from "zod";

type Report = z.output<typeof ReportDocument>;
type Drift = Report["drift"][number];
type PerRule = Report["sections"][number]["per_rule"][number];

/** The observations the view counts, in the order of spec 17.4. */
export const observations = [
  "as-set",
  "tighter",
  "weaker",
  "absent",
  "unmapped",
] as const;
export type Observation = (typeof observations)[number];

/** How a rule row says the config stands for the rule. */
const ruleObservations = [
  "held",
  "not held",
  "not observed",
  "as-set",
] as const;
export type RuleObservation = (typeof ruleObservations)[number];

// The report contract: a value a reader does not show reads as not observed,
// never as held.
const shownAs = (value: PerRule["observation"]): RuleObservation =>
  ruleObservations.find((o) => o === value) ?? "not observed";

export type HereCount =
  | {
      readonly observation: Observation;
      readonly kind: "count";
      readonly count: number;
    }
  | { readonly observation: Observation; readonly kind: "dash" };

export interface HereEntry {
  readonly entry: string;
  readonly kind: Drift["kind"];
}

export interface HereRule {
  readonly rule: string;
  readonly standing: PerRule["standing"];
  readonly marks: PerRule["marks"];
  readonly observation: RuleObservation;
  readonly provenance: PerRule["provenance"];
  /** The rule is not in the bundle the page shows: a report from another release. */
  readonly otherRelease: boolean;
}

export interface HereSection {
  /** The name only when the report carries it (the opt-in field), else the manifest digest (S48). */
  readonly label: string;
  readonly manifest: string;
  readonly rules: readonly HereRule[];
}

export interface HereView {
  readonly counts: readonly HereCount[];
  readonly entries: readonly HereEntry[];
  readonly sections: readonly HereSection[];
  readonly waivers: Report["waivers"];
  /** Both releases when the report's differs from the bundle's, else null. */
  readonly otherRelease: {
    readonly report: string;
    readonly bundle: string;
  } | null;
}

export function hereView(
  report: Report,
  bundle: {
    readonly release: string;
    readonly rules: ReadonlySet<string>;
  } | null,
): HereView {
  const rows = report.sections.flatMap((s) => s.per_rule);
  const counts = observations.map((observation): HereCount => {
    if (observation !== "as-set") {
      const count = report.drift.filter((d) => d.kind === observation).length;
      return { observation, kind: "count", count };
    }
    return rows.length === 0
      ? { observation, kind: "dash" }
      : {
          observation,
          kind: "count",
          count: rows.filter((r) => r.observation === observation).length,
        };
  });
  const other =
    bundle !== null && bundle.release !== report.release.version
      ? { report: report.release.version, bundle: bundle.release }
      : null;
  const sections = report.sections.map((s) => ({
    label: s.name === "" ? s.manifest : s.name,
    manifest: s.manifest,
    rules: s.per_rule.map((r) => ({
      rule: r.rule,
      standing: r.standing,
      marks: r.marks,
      observation: shownAs(r.observation),
      provenance: r.provenance,
      otherRelease: other !== null && bundle?.rules.has(r.rule) !== true,
    })),
  }));
  return {
    counts,
    entries: report.drift.map((d) => ({ entry: d.entry, kind: d.kind })),
    sections,
    waivers: report.waivers,
    otherRelease: other,
  };
}

export type Opened =
  | { readonly kind: "report"; readonly value: Report }
  | { readonly kind: "not-a-report" };

/** A file's text as a report, or not one. Pure. */
export function openedFrom(text: string): Opened {
  let json: unknown;
  try {
    json = JSON.parse(text);
  } catch {
    return { kind: "not-a-report" };
  }
  const found = parse(ReportDocument, json);
  return found.status === "ok"
    ? { kind: "report", value: found.value }
    : { kind: "not-a-report" };
}
