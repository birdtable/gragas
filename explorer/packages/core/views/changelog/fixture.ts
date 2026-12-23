// The page's rows of the fixture release, for this view's stories and
// browser journey; no hand-written document.
import type { LoadFailure, RowsDocumentValue } from "../../data/index.ts";
import { rowsOf } from "../../test/rows.ts";

export const fixturePage = (): RowsDocumentValue => rowsOf();

/** A release with no change recorded, for the Empty story's content path. */
export function barePage(): RowsDocumentValue {
  const page = rowsOf();
  return { ...page, documents: { ...page.documents, changelog: [] } };
}

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}
