// The rulebooks view's selectors: the chain this rulebook belongs to, as boxes
// with pins; its imports by part; governance and licences per kind, all from the
// page's rows. The rule maps alone are still the bundle's `rule_map`, a release
// document with no rows yet. Nothing names a project that pins the chain, and
// the withdrawn list is a separate signed file, so neither is here.
import type { BundleDocument } from "@gragas/contract";
import type * as z from "zod";
import type { RowsDocumentValue } from "../../data/rows.gen.ts";
import { dashable, type Dashable } from "../../messages/index.ts";
import { groupById } from "../../selectors/by-id.ts";

type RuleMap = z.output<typeof BundleDocument>["rule_map"];
type Rows = RowsDocumentValue["rows"];

export interface ChainBox {
  readonly role: "parent" | "this" | "import";
  readonly name: string;
  /** The pin: the version this bundle was built against. */
  readonly version: string;
  /** For an import, the parts taken, none written meaning every part; null for the others. */
  readonly parts: readonly string[] | null;
}

export interface ImportRow {
  readonly rulebook: string;
  readonly version: string;
  /** The parts taken; none written means every part. */
  readonly parts: readonly string[];
  readonly contentHash: string;
}

/** The counts of one rule map: rows kept, tighter, weaker, gone and new. */
export interface RuleMapRow {
  readonly rulebook: string;
  readonly kept: number;
  readonly tighter: number;
  readonly weaker: number;
  readonly gone: number;
  readonly new: number;
  /** Rows with a rule of this rulebook that arrived there, and rows with a rule that left this one. */
  readonly arrived: number;
  readonly left: number;
}

export interface LicenceRow {
  readonly kind: "rules" | "checker-code" | "presets";
  readonly licence: Dashable<string>;
}

export interface RulebooksView {
  readonly name: string;
  readonly version: string;
  readonly kind: string;
  readonly chain: readonly ChainBox[];
  readonly imports: readonly ImportRow[];
  readonly governance: {
    readonly contribution: string;
    readonly decisionRequired: boolean;
    readonly trialReleases: number;
    readonly reviewDays: number;
  };
  readonly licences: readonly LicenceRow[];
}

function ruleMapRow(map: RuleMap[number]): RuleMapRow {
  const count = (test: (row: (typeof map.rows)[number]) => boolean): number =>
    map.rows.filter(test).length;
  return {
    rulebook: map.rulebook,
    kept: count((r) => r.mark === "same"),
    tighter: count((r) => r.mark === "tighter"),
    weaker: count((r) => r.mark === "weaker"),
    gone: count((r) => r.left !== null && r.arrived === null),
    new: count((r) => r.left === null && r.arrived !== null),
    arrived: count((r) => r.arrived !== null),
    left: count((r) => r.left !== null),
  };
}

export function ruleMapRows(ruleMap: RuleMap): readonly RuleMapRow[] {
  return ruleMap.map(ruleMapRow);
}

const licence = (value: string): Dashable<string> =>
  dashable(value === "" ? null : value, "absent.none-recorded");

/** Null when the rows name no rulebook. */
export function rulebooksView(rows: Rows): RulebooksView | null {
  const [identity] = rows.identity;
  if (identity === undefined) return null;
  const parts = groupById(rows["import-parts"], (p) => p.rulebook);
  const imports = rows.imports.map((imp) => ({
    rulebook: imp.rulebook,
    version: imp.version,
    parts: (parts.get(imp.rulebook) ?? []).map((p) => p.part),
    contentHash: imp.content_hash,
  }));
  return {
    name: identity.name,
    version: identity.version,
    kind: identity.kind,
    chain: [
      ...rows.extends.map((parent) => ({
        role: "parent" as const,
        name: parent.rulebook,
        version: parent.version,
        parts: null,
      })),
      {
        role: "this",
        name: identity.name,
        version: identity.version,
        parts: null,
      },
      ...imports.map((imp) => ({
        role: "import" as const,
        name: imp.rulebook,
        version: imp.version,
        parts: imp.parts,
      })),
    ],
    imports,
    governance: {
      contribution: identity.contribution,
      decisionRequired: identity.decision_required,
      trialReleases: identity.trial_releases,
      reviewDays: identity.review_days,
    },
    licences: [
      { kind: "rules", licence: licence(identity.licence_rules) },
      { kind: "checker-code", licence: licence(identity.licence_checker_code) },
      { kind: "presets", licence: licence(identity.licence_presets) },
    ],
  };
}
