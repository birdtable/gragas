// What the coverage view shows of a project's holds.json: nothing where none was
// asked for, else the file's own numbers, and only when the page is of a release and the
// file is of that release.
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
      readonly kind: "not-ready";
      readonly written: string;
      readonly reader: string;
    }
  | {
      readonly kind: "other" | "unreleased";
      readonly rulebook: string;
      readonly version: string;
    }
  | { readonly kind: "numbers"; readonly holds: HoldsValue["holds"] };

export function projectHolds(
  snapshot: QuerySnapshot<HoldsValue>,
  document: RowsDocumentValue,
): ProjectHolds {
  const held = snapshot.data;
  if (held === undefined) {
    const failure =
      snapshot.error instanceof LoadError ? snapshot.error.failure : undefined;
    // A file the host said was there and is not is a failure like any other.
    if (snapshot.status !== "error") return { kind: "none" };
    return failure?.kind === "not-ready"
      ? {
          kind: "not-ready",
          written: failure.documentVersion,
          reader: failure.readerVersion,
        }
      : { kind: "failed" };
  }
  const { pin, holds } = held.value;
  const [page] = document.rows.identity;
  const of = { rulebook: pin.rulebook, version: pin.version };
  // Working files keep the last release's version, so a matching name and
  // version do not make them that release.
  if (!document.released) return { kind: "unreleased", ...of };
  if (pin.rulebook !== page?.name || pin.version !== page.version) {
    return { kind: "other", ...of };
  }
  return { kind: "numbers", holds };
}
