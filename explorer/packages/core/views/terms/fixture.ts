// The page's rows made from the fixture bundle, for this view's stories and
// browser tests, and the failure they show.
import type { LoadFailure } from "../../data/index.ts";

export { bundleOf, rowsOf } from "../../test/rows.ts";

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}
