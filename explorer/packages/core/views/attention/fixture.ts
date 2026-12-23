// The page's rows of the fixture release, for this view's stories and
// browser journey; no hand-written document.
import type { LoadFailure } from "../../data/index.ts";
import { rowsOf } from "../../test/rows.ts";

export { rowsOf };

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}

/** A day after every review-by the fixture holds, so each active rule is overdue. */
export const lateDay = "2027-04-01";
/** A day the fixture's review-by dates have not reached, so none is overdue. */
export const earlyDay = "2026-11-22";
