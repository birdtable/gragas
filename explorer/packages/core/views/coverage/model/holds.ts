// What the coverage view shows of a project's holds.json: nothing with no file,
// else the file's own numbers, and only when it is of the page's release.
// Nothing here is counted again from the page's rows.
import {
  LoadError,
  type HoldsValue,
  type QuerySnapshot,
} from "../../../data/index.ts";
import type { RowsDocumentValue } from "../../../data/rows.gen.ts";

export type ProjectHolds =
  | { readonly kind: "none" }
  | { readonly kind: "failed" }
  | {
      readonly kind: "other";
      readonly rulebook: string;
      readonly version: string;
    }
  | { readonly kind: "numbers"; readonly holds: HoldsValue["holds"] };

export function projectHolds(
  snapshot: QuerySnapshot<HoldsValue>,
  rows: RowsDocumentValue["rows"],
): ProjectHolds {
  const held = snapshot.data;
  if (held === undefined) {
    const missing =
      snapshot.error instanceof LoadError &&
      snapshot.error.failure.kind === "missing";
    return snapshot.status === "error" && !missing
      ? { kind: "failed" }
      : { kind: "none" };
  }
  const { pin, holds } = held.value;
  const [page] = rows.identity;
  if (pin.rulebook !== page?.name || pin.version !== page.version) {
    return { kind: "other", rulebook: pin.rulebook, version: pin.version };
  }
  return { kind: "numbers", holds };
}
