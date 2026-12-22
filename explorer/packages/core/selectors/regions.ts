// The two documents' data regions: the helper of data/states.ts with the
// rows' one emptiness (zero rules) named.
import type { ReportDocument } from "@gragas/contract";
import {
  dataRegion,
  type DataState,
  type QuerySnapshot,
  type RowsDocumentValue,
  reportFile,
  rowsFile,
} from "../data/index.ts";
import type * as z from "zod";

type Report = z.output<typeof ReportDocument>;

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

export function reportRegion(
  snapshot: QuerySnapshot<Report>,
  now: number,
): DataState<Report> {
  return dataRegion(reportFile, snapshot, now);
}
