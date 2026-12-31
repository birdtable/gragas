// The rulebooks view's selectors: the chain this rulebook belongs to, as boxes
// with pins and fingerprints; governance and licences per kind, all from the
// page's rows; the rule maps from the release's documents on the page. Nothing
// names a project that pins the chain, and the withdrawn list is a separate
// signed file, so neither is here.
import type { RowsDocumentValue } from "../../../data/rows.gen.ts";
import { dashable, type Dashable } from "../../../messages/index.ts";

type RuleMaps = RowsDocumentValue["documents"]["rule_maps"];
type Rows = RowsDocumentValue["rows"];

export interface ChainBox {
  readonly role: "layer" | "base" | "this";
  readonly name: string;
  /** The pin: the version this release was built against. */
  readonly version: string;
  /** The content hash of that release; null for this rulebook and where none is written. */
  readonly fingerprint: string | null;
}

/** The counts of one rule map: rows kept, tighter, weaker, gone and new. */
export interface RuleMapRow {
  /** Whose map it is, on a project of several rulebooks alone. */
  readonly book: string | undefined;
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
  readonly governance: {
    readonly contribution: string;
    readonly decisionRequired: boolean;
    readonly trialReleases: number;
    readonly reviewDays: number;
  };
  readonly licences: readonly LicenceRow[];
}

function ruleMapRow(map: RuleMaps[number]): RuleMapRow {
  const count = (test: (row: (typeof map.rows)[number]) => boolean): number =>
    map.rows.filter(test).length;
  return {
    book: map.rulebook,
    rulebook: map.toward,
    kept: count((r) => r.mark === "same"),
    tighter: count((r) => r.mark === "tighter"),
    weaker: count((r) => r.mark === "weaker"),
    gone: count((r) => r.left !== "" && r.arrived === ""),
    new: count((r) => r.left === "" && r.arrived !== ""),
    arrived: count((r) => r.arrived !== ""),
    left: count((r) => r.left !== ""),
  };
}

export function ruleMapRows(maps: RuleMaps): readonly RuleMapRow[] {
  return maps.map(ruleMapRow);
}

const licence = (value: string): Dashable<string> =>
  dashable(value === "" ? null : value, "absent.none-recorded");

/** Null when the rows name no rulebook. */
export function rulebooksView(rows: Rows): RulebooksView | null {
  const [identity] = rows.identity;
  if (identity === undefined) return null;
  const below = (
    role: "layer" | "base",
    row: Rows["bases"][number],
  ): ChainBox => ({
    role,
    name: row.rulebook,
    version: row.version,
    fingerprint: row.fingerprint === "" ? null : row.fingerprint,
  });
  const [base] = rows.base;
  return {
    name: identity.name,
    version: identity.version,
    kind: identity.kind,
    chain: [
      // The layers under the base come first, furthest first, as written.
      ...rows.bases
        .filter((row) => row.rulebook !== base?.rulebook)
        .map((row) => below("layer", row)),
      ...rows.base.map((row) => below("base", row)),
      {
        role: "this",
        name: identity.name,
        version: identity.version,
        fingerprint: null,
      },
    ],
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
