// The two documents' data regions: the helper of data/states.ts with the
// bundle's one emptiness (zero rules) named.
import type { BundleDocument, ReportDocument } from "@gragas/contract";
import {
  dataRegion,
  type DataState,
  type QuerySnapshot,
  type RowsDocumentValue,
} from "../data/index.ts";
import type * as z from "zod";

type Bundle = z.output<typeof BundleDocument>;
type Report = z.output<typeof ReportDocument>;

export function bundleRegion(
  snapshot: QuerySnapshot<Bundle>,
  now: number,
): DataState<Bundle> {
  return dataRegion("bundle.json", snapshot, now, (b) => b.rules.length === 0);
}

/** The page's rows, empty as the bundle is: with no rule. */
export function rowsRegion(
  snapshot: QuerySnapshot<RowsDocumentValue>,
  now: number,
): DataState<RowsDocumentValue> {
  return dataRegion(
    "rows.json",
    snapshot,
    now,
    (d) => d.rows["rule-prose"].length === 0,
  );
}

/**
 * The rows' region for a view that still takes something from the bundle: it
 * holds back until both are there, so nothing is drawn empty for not having
 * been read. A state without a value keeps the name of its file, so Retry asks
 * for that one.
 */
export function joinedRegion<T>(
  rows: DataState<RowsDocumentValue>,
  bundle: DataState<Bundle>,
  join: (rows: RowsDocumentValue["rows"], bundle: Bundle) => T,
): DataState<T> {
  if (rows.state !== "ready" && rows.state !== "stale") return rows;
  if (bundle.state !== "ready" && bundle.state !== "stale") return bundle;
  const value = join(rows.value.rows, bundle.value);
  return rows.state === "stale" ? { ...rows, value } : { ...bundle, value };
}

export function reportRegion(
  snapshot: QuerySnapshot<Report>,
  now: number,
): DataState<Report> {
  return dataRegion("report.json", snapshot, now);
}
