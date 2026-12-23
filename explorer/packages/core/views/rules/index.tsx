// The rules view's entry: the manifest the shell registers and the
// plain-props `RulesView` an embed mounts with filters its host holds. The page
// is the one place that reads the data module: it takes the rows the route
// already loaded from the cache, words their state, and hands the view plain
// props. It never shows a project's overrides or report (spec: the view states
// the rulebook only).
import { skipToken, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactElement } from "react";
import {
  freshness,
  keys,
  retryLoad,
  type DataState,
  type Loaded,
  rowsFile,
} from "../../data/index.js";
import type { RowsDocumentValue } from "../../data/rows.gen.ts";
import { rowsRegion } from "../../selectors/regions.ts";
import { filtersSchema, type Filters } from "./model/filters.ts";
import { RulesView } from "./rules-view.tsx";

export { filtersSchema, filterNames, searchNames } from "./model/filters.ts";
export type { Filters } from "./model/filters.ts";
export { RulesView, states } from "./rules-view.tsx";
export type { RulesViewProps } from "./rules-view.tsx";
export {
  countsFor,
  filterRules,
  groupByPart,
  rulesOf,
} from "./model/selectors.ts";

function Page({
  search,
  onSearch,
  onBack,
}: Readonly<{
  search: Filters;
  params: Readonly<Record<string, string>>;
  onSearch?: (next: Filters, how?: "push") => void;
  onBack?: (() => void) | undefined;
}>): ReactElement {
  const client = useQueryClient();
  // The route has asked for the rows before it draws the page; this only reads.
  const snapshot = useQuery<Loaded<RowsDocumentValue>>({
    queryKey: keys.rows(),
    queryFn: skipToken,
    ...freshness,
  });
  // The clock is state, not a render-time read, so a stale banner's age moves.
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const tick = setInterval(() => {
      setNow(Date.now());
    }, 30_000);
    return () => {
      clearInterval(tick);
    };
  }, []);
  const loaded = rowsRegion(snapshot, now);
  const region: DataState<RowsDocumentValue["rows"]> =
    loaded.state === "ready" || loaded.state === "stale"
      ? { ...loaded, value: loaded.value.rows }
      : loaded;
  return (
    <RulesView
      region={region}
      filters={search}
      onFilters={(next, how) => {
        onSearch?.(next, how);
      }}
      onBack={onBack}
      onRetry={() => {
        void retryLoad(client, rowsFile);
      }}
    />
  );
}

export const rulesManifest = { search: filtersSchema, Page } as const;
