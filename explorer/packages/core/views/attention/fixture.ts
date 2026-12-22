// The fixture bundle the Go side ships and the page's rows made from it, for
// this view's stories and browser journey; no hand-written document.
import type { LoadFailure } from "../../data/index.ts";
import { bundleOf, rowsOf } from "../../test/rows.ts";
import type { AttentionData } from "./selectors.ts";

export { bundleOf, rowsOf };

export function dataOf(bundle = bundleOf()): AttentionData {
  return { rows: rowsOf(bundle).rows, kept: bundle };
}

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}

/** A day after every review-by the fixture holds, so each active rule is overdue. */
export const lateDay = "2027-04-01";
/** A day the fixture's review-by dates have not reached, so none is overdue. */
export const earlyDay = "2026-11-22";
