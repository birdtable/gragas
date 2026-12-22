// The engine's SQL run on DuckDB's browser build, in tests only: its tables and
// views, made from the table files by the loader, and the saved queries run on
// them by name. The SQL is generated from the engine's (shared-sql.gen.ts). Like
// the loader, it opens no database: the caller hands it one.
import * as z from "zod";
import {
  loadRuleFiles,
  type LoaderConnection,
  type LoaderDatabase,
  type RuleFile,
} from "./loader.ts";
import { numbered, savedQueries, tables, views } from "./shared-sql.gen.ts";

/** The value of one parameter of a saved query. */
export type QueryValue = string | boolean | readonly string[];

/** A saved query: its name and its SELECT, with a $name for each parameter. */
export interface SavedQuery {
  readonly name: string;
  readonly sql: string;
}

// The result of a query, as DuckDB's Arrow table gives its rows.
const ResultSchema = z.custom<{ toArray(): { toJSON(): unknown }[] }>(
  (value) => typeof value === "object" && value !== null && "toArray" in value,
  "not a query result",
);
const RowSchema = z.record(z.string(), z.unknown());

// The value as SQL writes it. The browser build binds a prepared statement's
// parameters by position alone and no list at all, so the values are written
// into the statement that runs it.
function literal(value: QueryValue): string {
  if (typeof value === "boolean") return String(value);
  if (typeof value === "string") return `'${value.replaceAll("'", "''")}'`;
  return `[${value.map(literal).join(", ")}]`;
}

// A row as plain data: a BIGINT comes as a bigint, which the expected rows hold
// as a number.
function plain(row: unknown): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(RowSchema.parse(row)).map(([name, value]) => [
      name,
      typeof value === "bigint" ? Number(value) : value,
    ]),
  );
}

function failed(what: string, cause: unknown): Error {
  const said = cause instanceof Error ? cause.message : String(cause);
  return new Error(`${what}: ${said}`, { cause });
}

/**
 * Makes every table from its file, <table>.jsonl, then the views. A table with no
 * file is made empty, and a file that names no table is refused.
 */
export async function makeStore(
  database: LoaderDatabase,
  connection: LoaderConnection,
  files: readonly RuleFile[],
): Promise<void> {
  const byName = new Map(files.map((file) => [file.path, file]));
  if (byName.size !== files.length) {
    throw new Error("queries: a table file is given twice");
  }
  const sources = Object.entries(tables).map(([table, columns]) => {
    const path = `${table}.jsonl`;
    const file = byName.get(path) ?? { path, bytes: new Uint8Array() };
    byName.delete(path);
    const number = numbered[table];
    if (number === undefined) return { table, columns, files: [file] };
    const read = Object.fromEntries(
      Object.entries(columns).filter(([name]) => name !== number),
    );
    return { table, columns: read, files: [file], numbered: number };
  });
  if (byName.size > 0) {
    throw new Error(
      `queries: no table is read from ${[...byName.keys()].join(", ")}`,
    );
  }
  await loadRuleFiles(database, connection, sources);
  for (const view of views) {
    try {
      await connection.query(
        `CREATE OR REPLACE VIEW ${view.name} AS ${view.sql}`,
      );
    } catch (cause) {
      throw failed(`view ${view.name}`, cause);
    }
  }
}

/**
 * Runs the saved query of this name with its parameters, each under its name,
 * and returns its rows. A query that fails says its name and the engine's own
 * error.
 */
export async function runSavedQuery(
  connection: LoaderConnection,
  name: string,
  params: Readonly<Record<string, QueryValue>>,
  queries: readonly SavedQuery[] = savedQueries,
): Promise<readonly Record<string, unknown>[]> {
  const query = queries.find((candidate) => candidate.name === name);
  if (query === undefined) {
    throw new Error(`saved query ${name}: no saved query has this name`);
  }
  try {
    const given = Object.entries(params)
      .map(([key, value]) => `"${key}" := ${literal(value)}`)
      .join(", ");
    await connection.query(`PREPARE saved AS ${query.sql}`);
    try {
      const result = ResultSchema.parse(
        await connection.query(
          given === "" ? "EXECUTE saved" : `EXECUTE saved(${given})`,
        ),
      );
      return result.toArray().map((row) => plain(row.toJSON()));
    } finally {
      await connection.query("DEALLOCATE saved");
    }
  } catch (cause) {
    throw failed(`saved query ${name}`, cause);
  }
}
