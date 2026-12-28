// The one query client (react.server-state.1): the single cache of
// the documents, keys from keys.ts and freshness from policy.ts. The root
// route's loader is `loadRoot`, a plain function that asks the client; no
// component fetches, and no effect does.
import { QueryClient, type QueryExecuteOptions } from "@tanstack/react-query";
import { keys } from "./keys.ts";
import {
  loadHolds,
  loadProofGrid,
  loadRows,
  type DataSource,
  type DocumentFile,
  type HoldsValue,
  type Loaded,
  type ProofGridValue,
} from "./load.ts";
import { askedAgain, freshness } from "./policy.ts";
import type { DocumentKey } from "./keys.ts";
import type { RowsDocumentValue } from "./rows.gen.ts";

export type DocumentQuery<T> = QueryExecuteOptions<
  Loaded<T>,
  Error,
  Loaded<T>,
  Loaded<T>,
  DocumentKey
>;

export function createExplorerClient(): QueryClient {
  return new QueryClient({ defaultOptions: { queries: freshness } });
}

/**
 * Whether the rows were read and hold no rule with this id. A load that failed
 * says nothing of the rule, so it is not missing.
 */
export async function ruleIsMissing(
  client: QueryClient,
  source: DataSource,
  id: string,
): Promise<boolean> {
  const loaded = await client.query(rowsQuery(source)).catch(() => null);
  return loaded !== null && !loaded.value.rows.rules.some((r) => r.id === id);
}

/** The file the views are drawn from. */
export const rowsFile = "rows.json";

const nameOf: Record<DocumentFile, keyof typeof keys> = {
  "holds.json": "holds",
  "proof.json": "proof",
  "rows.json": "rows",
};

// A load that failed is read from the cache, so nothing that asks ever throws.
async function settled(load: Promise<unknown>): Promise<void> {
  await load.then(
    () => undefined,
    () => undefined,
  );
}

// How each client last asked for each file, kept for Retry. The cache cannot
// say: a view reads it with skipToken, which takes the place of the query
// function, and a query with only such readers is one a refetch leaves out.
const askedFor = new WeakMap<
  QueryClient,
  Map<DocumentFile, () => Promise<void>>
>();

function documentQuery<T>(
  file: DocumentFile,
  load: () => Promise<Loaded<T>>,
): DocumentQuery<T> {
  const query: DocumentQuery<T> = {
    queryKey: keys[nameOf[file]](),
    queryFn: ({ client }) => {
      const asked =
        askedFor.get(client) ?? new Map<DocumentFile, () => Promise<void>>();
      askedFor.set(client, asked);
      asked.set(file, () => settled(client.query({ ...query, ...askedAgain })));
      return load();
    },
    ...freshness,
  };
  return query;
}

/** Never part of the root load: a view that wants the grid asks for it. */
export function proofQuery(source: DataSource): DocumentQuery<ProofGridValue> {
  return documentQuery("proof.json", () => loadProofGrid(source));
}

export function holdsQuery(source: DataSource): DocumentQuery<HoldsValue> {
  return documentQuery("holds.json", () => loadHolds(source));
}

export function rowsQuery(
  source: DataSource,
): DocumentQuery<RowsDocumentValue> {
  return documentQuery("rows.json", () => loadRows(source));
}

/**
 * The root route's loader: starts the page's rows, which the shell waits on,
 * and never throws; a failure is read from the cache by the data region.
 */
export async function loadRoot(
  client: QueryClient,
  source: DataSource,
): Promise<void> {
  await startRows(client, source);
}

/** Starts the page's rows, for the route of a view that reads them. */
export async function startRows(
  client: QueryClient,
  source: DataSource,
): Promise<void> {
  await settled(client.query(rowsQuery(source)));
}

/**
 * Starts a project's holds.json, for the one view that shows it, once the rows
 * are read: only a hosted page, whose rows came over the network, and only one
 * whose host says the file is there, asks for it. A page that carries its data
 * in itself reads none.
 */
export async function startHolds(
  client: QueryClient,
  source: DataSource,
): Promise<void> {
  const rows = client.getQueryData<Loaded<RowsDocumentValue>>(keys.rows());
  if (source.holds !== true || rows?.from !== "network") return;
  await settled(client.query(holdsQuery(source)));
}

/** Retry, offered on every failed load: asks again whatever the freshness says. */
export async function retryLoad(
  client: QueryClient,
  file: DocumentFile,
): Promise<void> {
  const again = askedFor.get(client)?.get(file);
  if (again === undefined) {
    // Retry is offered on a load that ran, so this is a fault in the page.
    throw new Error(`Retry of ${file}, which this page never asked for`);
  }
  await again();
}
