// The health view's selectors: the seven numbers the release
// claims, in the order the spec names them, each with its unit and the key of
// the words that derive it; the sets (an overlay has two, S54); the proof pass
// rate's honest counts; and the changes of this release from the changelog.
// They read the page's rows and documents and take nothing else. A number is the one
// the release computed, never recomputed here; one the release has no value
// for is a dash with the reason the release gives, never a 0 (web.states.5). Health names no project and
// folds no signal in (S29).
import type { HealthNumbersReason } from "@gragas/contract";
import type { RowsDocumentValue } from "../../../data/index.ts";
import {
  dash,
  dashable,
  type Dashable,
  type MessageKey,
} from "../../../messages/index.ts";

type Documents = RowsDocumentValue["documents"];

/** The seven names, in the order of S29. */
export const healthNames = [
  "rules-held",
  "entries-explained",
  "proof-pass-rate",
  "completeness",
  "review-currency",
  "attention-size",
  "days-to-active-median",
] as const;

export type HealthName = (typeof healthNames)[number];

/** A ratio is shown as a percentage, a count as itself, a median in days. */
export type Unit = "ratio" | "count" | "days";

const units: Readonly<Record<HealthName, Unit>> = {
  "rules-held": "ratio",
  "entries-explained": "ratio",
  "proof-pass-rate": "ratio",
  completeness: "ratio",
  "review-currency": "ratio",
  "attention-size": "count",
  "days-to-active-median": "days",
};

/** The message keys of a number's label and its derivation, from its name. */
export const labelKeys = {
  "rules-held": "health.label.rules-held",
  "entries-explained": "health.label.entries-explained",
  "proof-pass-rate": "health.label.proof-pass-rate",
  completeness: "health.label.completeness",
  "review-currency": "health.label.review-currency",
  "attention-size": "health.label.attention-size",
  "days-to-active-median": "health.label.days-to-active-median",
} as const satisfies Readonly<Record<HealthName, MessageKey>>;

export const derivationKeys = {
  "rules-held": "health.derivation.rules-held",
  "entries-explained": "health.derivation.entries-explained",
  "proof-pass-rate": "health.derivation.proof-pass-rate",
  completeness: "health.derivation.completeness",
  "review-currency": "health.derivation.review-currency",
  "attention-size": "health.derivation.attention-size",
  "days-to-active-median": "health.derivation.days-to-active-median",
} as const satisfies Readonly<Record<HealthName, MessageKey>>;

/** The words for each reason a release gives for a number with no value. */
export const reasonKeys = {
  "no rules": "health.no-rules",
  "no rule is active or trial": "health.reason.no-live-rule",
  "the rulebook has no entries": "health.reason.no-entries",
  "no proof ran": "health.reason.no-proof",
  "a proof is out of date": "health.reason.stale-proof",
  "no rule is active": "health.reason.no-active-rule",
  "no live rule has a review-by": "health.reason.no-review-by",
  "no rule went from proposed to active in the history":
    "health.reason.no-activation",
  "the parent's release holds no history": "health.reason.parent-history",
} as const satisfies Readonly<Record<HealthNumbersReason, MessageKey>>;

/** What the proof grid says about the pass rate: only a run that passed or failed counts. */
export interface ProofCounts {
  readonly ran: number;
  readonly passed: number;
  readonly notRun: number;
}

export interface HealthTile {
  readonly name: HealthName;
  readonly unit: Unit;
  readonly label: MessageKey;
  readonly derivation: MessageKey;
  /** The number the release computed, or a dash with the release's reason. */
  readonly value: Dashable<number>;
  /** The change against the previous release: health.json keeps only this release's numbers. */
  readonly change: Dashable<number>;
  /** For the proof pass rate alone: how many ran, of how many results. */
  readonly proof: Dashable<ProofCounts> | null;
}

export type SetRole = "own" | "resolved";

export interface HealthSet {
  readonly role: SetRole;
  /** Seven tiles, or a dash for the whole set when the release does not carry it. */
  readonly tiles: Dashable<readonly HealthTile[]>;
}

export interface ChangeCount {
  readonly change: (typeof kinds)[number];
  readonly count: number;
}

export interface ChangeSummary {
  /** The release the changelog entries below are of. */
  readonly release: string;
  /** The release before it that the changelog names, if it names one. */
  readonly previous: Dashable<string>;
  readonly total: number;
  readonly byKind: readonly ChangeCount[];
}

export interface HealthView {
  readonly release: string;
  readonly kind: string;
  readonly sets: readonly HealthSet[];
  readonly changes: ChangeSummary;
}

const kinds = [
  "added",
  "changed",
  "weakened",
  "tightened",
  "retired",
  "restored",
  "replaced",
] as const;

function version(text: string): number[] {
  return text.split(".").map(Number);
}

function earlier(a: string, b: string): number {
  const x = version(a);
  const y = version(b);
  for (let i = 0; i < 3; i += 1) {
    const d = (x[i] ?? 0) - (y[i] ?? 0);
    if (d !== 0) return d;
  }
  return 0;
}

function proofCounts(cells: Documents["proof"]): Dashable<ProofCounts> {
  // A grid with no cell counts nothing: "0 of 0" would read as a run.
  if (cells.length === 0) return dash("absent.none-recorded");
  const results = cells.map((p) => p.result);
  const passed = results.filter((r) => r === "pass").length;
  const failed = results.filter((r) => r === "fail").length;
  return {
    kind: "value",
    value: {
      ran: passed + failed,
      passed,
      notRun: results.filter((r) => r === "not run").length,
    },
  };
}

// The page's schema takes any text for a reason: one the contract does not name
// has no words here, and reads as none recorded.
function reasonKey(reason: string): MessageKey {
  const known: Readonly<Record<string, MessageKey>> = reasonKeys;
  return known[reason] ?? "absent.none-recorded";
}

function tilesOf(
  numbers: Documents["health"],
  proof: Dashable<ProofCounts>,
): readonly HealthTile[] {
  return healthNames.map((name) => {
    const found = numbers.find((n) => n.name === name);
    return {
      name,
      unit: units[name],
      label: labelKeys[name],
      derivation: derivationKeys[name],
      value: dashable(found?.value, reasonKey(found?.reason ?? "")),
      change: dash("absent.contract-gap"),
      proof: name === "proof-pass-rate" ? proof : null,
    };
  });
}

function changesOf(
  changelog: Documents["changelog"],
  release: string,
): ChangeSummary {
  const entries = changelog.find((r) => r.version === release)?.entries ?? [];
  const before = changelog
    .map((r) => r.version)
    .filter((r) => earlier(r, release) < 0)
    .sort(earlier);
  return {
    release,
    previous: dashable(before.at(-1), "absent.none-recorded"),
    total: entries.length,
    byKind: kinds
      .map((change) => ({
        change,
        count: entries.filter((e) => e.change === change).length,
      }))
      .filter((c) => c.count > 0),
  };
}

export function healthView({ rows, documents }: RowsDocumentValue): HealthView {
  const kind = rows.identity[0]?.kind ?? "";
  // The newest release of the changelog is the one the page was made with.
  const release = documents.changelog
    .map((r) => r.version)
    .sort(earlier)
    .at(-1);
  // health.json holds the release's own set.
  const own: HealthSet = {
    role: "own",
    tiles: {
      kind: "value",
      value: tilesOf(documents.health, proofCounts(documents.proof)),
    },
  };
  // An overlay publishes two labelled sets (S54); the release holds one set,
  // so the other is a dash until the contract names it.
  const sets: readonly HealthSet[] =
    kind === "overlay"
      ? [own, { role: "resolved", tiles: dash("absent.contract-gap") }]
      : [own];
  return {
    release: release ?? "",
    kind,
    sets,
    changes: changesOf(documents.changelog, release ?? ""),
  };
}

/** One rulebook's numbers on a project of several, and its name. */
export interface BookHealth {
  readonly rulebook: string | undefined;
  readonly view: HealthView;
}

/**
 * One view for each release the page shows: several rulebooks' numbers are not
 * added up. A shared rule's proof cells do not say whose they are, so no
 * rulebook of several counts them.
 */
export function healthViews(page: RowsDocumentValue): readonly BookHealth[] {
  const { releases } = page.rows;
  if (releases === undefined) {
    return [{ rulebook: undefined, view: healthView(page) }];
  }
  return releases.map(({ rulebook }) => {
    const view = healthView({
      ...page,
      documents: {
        ...page.documents,
        changelog: page.documents.changelog.filter(
          (r) => r.rulebook === rulebook,
        ),
        health: page.documents.health.filter((n) => n.rulebook === rulebook),
      },
    });
    return { rulebook, view: { ...view, sets: view.sets.map(uncounted) } };
  });
}

function uncounted(set: HealthSet): HealthSet {
  if (set.tiles.kind === "dash") return set;
  const value = set.tiles.value.map((tile) =>
    tile.proof === null
      ? tile
      : { ...tile, proof: dash("absent.contract-gap") },
  );
  return { ...set, tiles: { kind: "value", value } };
}
