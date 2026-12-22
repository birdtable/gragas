// What this view's stories and browser tests draw: the page's rows made from
// the fixture bundle, and the failure of a load.
import type { LoadFailure } from "../../data/index.ts";

export { bundleOf, rowsOf } from "../../test/rows.ts";

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}
