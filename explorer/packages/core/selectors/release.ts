// The marks every view carries: an unreleased page, and a page with no release.
import type { RowsDocumentValue } from "../data/rows.gen.ts";

export interface ViewMarks {
  readonly unreleased: boolean;
}

/** Computed once, here, so no view decides it alone. */
export function viewMarks(page: RowsDocumentValue): ViewMarks {
  return { unreleased: !page.released };
}

/**
 * Whether the page was made with a release: without one every list of its
 * documents is empty, and a view says so rather than that a list is empty.
 */
export function hasRelease(documents: RowsDocumentValue["documents"]): boolean {
  return Object.values(documents).some((list) => list.length > 0);
}
