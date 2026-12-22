// The marks every view carries: an unreleased page and a report from another release than the page's.
import type { ReportDocument } from "@gragas/contract";
import type * as z from "zod";
import type { RowsDocumentValue } from "../data/rows.gen.ts";

type Report = z.output<typeof ReportDocument>;

export interface ViewMarks {
  readonly unreleased: boolean;
}

/** Computed once, here, so no view decides it alone. */
export function viewMarks(page: RowsDocumentValue): ViewMarks {
  return { unreleased: !page.released };
}

export interface OtherRelease {
  readonly reportRelease: string;
  readonly bundleRelease: string;
}

/** The banner's content: set when the report's release is not the given one. */
export function otherRelease(
  release: string,
  report: Report,
): OtherRelease | null {
  if (report.release.version === release) return null;
  return {
    reportRelease: report.release.version,
    bundleRelease: release,
  };
}

/**
 * Whether the page was made with a release: without one every list of its
 * documents is empty, and a view says so rather than that a list is empty.
 */
export function hasRelease(documents: RowsDocumentValue["documents"]): boolean {
  return Object.values(documents).some((list) => list.length > 0);
}
