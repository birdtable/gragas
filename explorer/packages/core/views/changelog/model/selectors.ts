// The changelog view's selectors: the releases of the changelog, newest first,
// each with its bump kind and date, and each change with its consumer action,
// its remedy and its diff link. They read the page's rows and documents and
// nothing else (web.structure.5). The view cannot say
// which action applies to a given project: upgrade works that out from the
// lock, so an action is shown as the changelog states it. A change whose action
// the changelog leaves empty is "none", said as such; a value it does not state
// is a dash with its reason (web.states.5).
import { Url } from "@gragas/contract";
import type { RowsDocumentValue } from "../../../data/index.ts";
import { dashable, type Dashable } from "../../../messages/index.ts";

type Entry =
  RowsDocumentValue["documents"]["changelog"][number]["entries"][number];

/** The kinds of change the changelog records, in the contract's order. */
export const changeKinds = [
  "added",
  "changed",
  "weakened",
  "tightened",
  "retired",
  "restored",
  "replaced",
] as const;
export type ChangeKind = (typeof changeKinds)[number];

const bumpKinds = ["major", "minor", "patch"] as const;
export type BumpKind = (typeof bumpKinds)[number];

/** What the consumer does about a change: nothing, or the sentence the changelog gives. */
export type ActionFilter = "some" | "none";

export interface Filters {
  readonly change?: ChangeKind | undefined;
  readonly action?: ActionFilter | undefined;
}

export type EntityKind = "rule" | "term" | "checker-code" | "other";

export interface ChangeRow {
  /** The entity as the changelog names it: `rule:go.errors.1`. */
  readonly entity: string;
  readonly entityKind: EntityKind;
  /** The part of the entity after its kind: `go.errors.1`. */
  readonly id: string;
  /** Absent when the changelog's word is none of the contract's. */
  readonly change: ChangeKind | undefined;
  readonly sentence: Dashable<string>;
  /** The consumer action, or "none" when the changelog states none. */
  readonly action:
    | { readonly kind: "none" }
    | { readonly kind: "given"; readonly text: string };
  readonly remedy: Dashable<string>;
  readonly diff: string | null;
  /** The entity is a rule the rulebook holds, so its rule view exists. */
  readonly ruleView: boolean;
  /** The change retires or replaces the entity. */
  readonly leaves: boolean;
}

export interface ReleaseBlock {
  /** Whose release it is, on a project of several rulebooks alone. */
  readonly rulebook: string | undefined;
  readonly version: string;
  readonly bump: Dashable<BumpKind>;
  readonly date: Dashable<string>;
  /** Every change of the release, before the filters. */
  readonly total: number;
  /** The changes that pass the filters. */
  readonly rows: readonly ChangeRow[];
}

export interface ChangelogView {
  /** Newest release first; a release with no matching change is left out. */
  readonly releases: readonly ReleaseBlock[];
  /** Every release of the changelog, with the filters off. */
  readonly releaseCount: number;
  readonly changeCount: number;
  readonly shown: number;
  /** The kinds of change present, in the contract's order. */
  readonly kinds: readonly ChangeKind[];
}

function parts(version: string): readonly number[] {
  return version.split(".").map((p) => Number.parseInt(p, 10));
}

/** Semver order, newest first. */
export function newestFirst(a: string, b: string): number {
  const x = parts(a);
  const y = parts(b);
  for (let i = 0; i < 3; i += 1) {
    const d = (y[i] ?? 0) - (x[i] ?? 0);
    if (d !== 0) return d;
  }
  return 0;
}

function entityKindOf(kind: string): EntityKind {
  if (kind === "rule" || kind === "term" || kind === "checker-code")
    return kind;
  return "other";
}

// The page's schema takes any text for a kind, a bump and a link. Each is drawn
// only when it is one the contract takes: an unknown word is a dash, and no
// other scheme than the contract's is an address on the page.
function rowOf(entry: Entry, rules: ReadonlySet<string>): ChangeRow {
  const colon = entry.entity.indexOf(":");
  const kind = colon < 0 ? "" : entry.entity.slice(0, colon);
  const id = colon < 0 ? entry.entity : entry.entity.slice(colon + 1);
  const entityKind = entityKindOf(kind);
  const change = changeKinds.find((k) => k === entry.change);
  return {
    entity: entry.entity,
    entityKind,
    id,
    change,
    sentence: dashable(
      entry.sentence === "" ? null : entry.sentence,
      "absent.none-recorded",
    ),
    action:
      entry.consumer_action === ""
        ? { kind: "none" }
        : { kind: "given", text: entry.consumer_action },
    remedy: dashable(
      entry.remedy === "" ? null : entry.remedy,
      "absent.none-recorded",
    ),
    diff: Url.safeParse(entry.diff).data ?? null,
    ruleView: entityKind === "rule" && rules.has(id),
    leaves: change === "retired" || change === "replaced",
  };
}

function passes(row: ChangeRow, filters: Filters): boolean {
  if (filters.change !== undefined && row.change !== filters.change) {
    return false;
  }
  if (filters.action === "none" && row.action.kind !== "none") return false;
  if (filters.action === "some" && row.action.kind === "none") return false;
  return true;
}

/** The changelog of the release, grouped by release and filtered. */
export function changelogView(
  { rows, documents }: RowsDocumentValue,
  filters: Filters = {},
): ChangelogView {
  const rules = new Set(rows.rules.map((r) => r.id));
  // Each rulebook's releases stand together, in the pin's order.
  const books = documents.changelog.map((r) => r.rulebook);
  const releases = [...documents.changelog].sort(
    (a, b) =>
      books.indexOf(a.rulebook) - books.indexOf(b.rulebook) ||
      newestFirst(a.version, b.version),
  );
  const blocks = releases.map(
    ({ rulebook, version, bump, date, entries }): ReleaseBlock => ({
      rulebook,
      version,
      bump: dashable(
        bumpKinds.find((k) => k === bump),
        "absent.none-recorded",
      ),
      date: dashable(date === "" ? null : date, "absent.none-recorded"),
      total: entries.length,
      rows: entries
        .map((e) => rowOf(e, rules))
        .filter((row) => passes(row, filters)),
    }),
  );
  const all = releases.flatMap((r) => r.entries);
  const present = new Set(all.map((e) => e.change));
  return {
    releases: blocks.filter((b) => b.rows.length > 0),
    releaseCount: blocks.length,
    changeCount: all.length,
    shown: blocks.reduce((n, b) => n + b.rows.length, 0),
    kinds: changeKinds.filter((k) => present.has(k)),
  };
}
