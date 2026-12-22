// The one query client (react.server-state.1): the single cache of
// the two documents, keys from keys.ts and freshness from policy.ts. The root
// route's loader is `loadRoot`, a plain function that asks the client; no
// component fetches, and no effect does.
import { QueryClient, type QueryExecuteOptions } from "@tanstack/react-query";
import { keys } from "./keys.ts";
import {
  loadProofGrid,
  loadReport,
  loadRows,
  type DataSource,
  type DocumentFile,
  type Loaded,
  type ProofGridValue,
  type ReportValue,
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

/** The file of the suite's report. */
export const reportFile = "report.json";

/** The files the page asks for: a release's bundle.json is not one. */
type AskedFile = Exclude<DocumentFile, "bundle.json">;

const nameOf: Record<AskedFile, keyof typeof keys> = {
  "report.json": "report",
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
  file: AskedFile,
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

export function reportQuery(source: DataSource): DocumentQuery<ReportValue> {
  return documentQuery("report.json", () => loadReport(source));
}

/** Never part of the root load: a view that wants the grid asks for it. */
export function proofQuery(source: DataSource): DocumentQuery<ProofGridValue> {
  return documentQuery("proof.json", () => loadProofGrid(source));
}

export function rowsQuery(
  source: DataSource,
): DocumentQuery<RowsDocumentValue> {
  return documentQuery("rows.json", () => loadRows(source));
}

/**
 * The root route's loader: starts the page's rows, which the shell waits on,
 * and, in the standalone packaging, the report, and never throws; a failure is
 * read from the cache by the data region.
 */
export async function loadRoot(
  client: QueryClient,
  source: DataSource,
  standalone: boolean,
): Promise<void> {
  await Promise.all([
    startRows(client, source),
    standalone ? settled(client.query(reportQuery(source))) : undefined,
  ]);
}

/** Starts the page's rows, for the route of a view that reads them. */
export async function startRows(
  client: QueryClient,
  source: DataSource,
): Promise<void> {
  await settled(client.query(rowsQuery(source)));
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
