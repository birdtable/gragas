// The rows and rule maps made from the bundle the Go side ships as its fixture,
// for this view's stories and browser journey; no hand-written document.
import type { LoadFailure } from "../../data/index.ts";
import { bundleOf, rowsOf } from "../../test/rows.ts";

export const fixtureRows = rowsOf().rows;
export const fixtureMaps = bundleOf().rule_map;

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}
