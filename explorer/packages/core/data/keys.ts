// Every query key, from this one file (react.server-state.1): a key is written
// nowhere else, so a document has one cache entry and one name.
// The one namespace, declared once (react.server-state.2).
const documents = "document";

export const keys = {
  bundle: () => [documents, "bundle"] as const,
  report: () => [documents, "report"] as const,
  proof: () => [documents, "proof"] as const,
  rows: () => [documents, "rows"] as const,
} as const;

export type DocumentKey =
  | ReturnType<typeof keys.bundle>
  | ReturnType<typeof keys.report>
  | ReturnType<typeof keys.proof>
  | ReturnType<typeof keys.rows>;
