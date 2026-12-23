// A data region's states but ready (web.states.6), as a view is handed them.
// "Not ready" is a document newer than the reader, which a view shows as its
// error.
import type { DataState, LoadFailure } from "../data/index.ts";

const file = "rows.json";
const failed = (cause: LoadFailure): DataState<never> => ({
  state: "error",
  file,
  cause,
  retry: true,
});

export const unready: Readonly<Record<string, DataState<never>>> = {
  loading: { state: "loading", file },
  "empty, the file missing": {
    state: "empty",
    file,
    why: "missing",
    retry: true,
  },
  "empty, no rows": { state: "empty", file, why: "no-rows" },
  "failed request": failed({ kind: "http", file, status: 500 }),
  "not ready": failed({
    kind: "not-ready",
    file,
    documentVersion: "2.0.0",
    readerVersion: "1.0.0",
  }),
  disconnected: { state: "disconnected", file, at: 0, retry: true },
};
