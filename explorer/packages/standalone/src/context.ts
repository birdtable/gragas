// What every route's loader is handed: the one query client and the data
// source. A loader asks the client; the router keeps no cache of its own
// (react.routing.5). `embed` is the iframe entry's embed mode, read once at
// its start; the standalone entry is never in it.
import type { DataSource } from "@gragas/core";
import type { QueryClient } from "@tanstack/react-query";

export interface RouterContext {
  readonly client: QueryClient;
  readonly source: DataSource;
  readonly embed: boolean;
}
