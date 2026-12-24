// The rows' data region: the helper of data/states.ts with the rows' one
// emptiness (zero rules) named.
import {
  dataRegion,
  type DataState,
  type QuerySnapshot,
  type RowsDocumentValue,
  rowsFile,
} from "../data/index.ts";

/** The page's rows, empty with no rule. */
export function rowsRegion(
  snapshot: QuerySnapshot<RowsDocumentValue>,
  now: number,
): DataState<RowsDocumentValue> {
  return dataRegion(
    rowsFile,
    snapshot,
    now,
    (d) => d.rows["rule-prose"].length === 0,
  );
}
