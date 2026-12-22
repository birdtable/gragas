// The node opener of DuckDB's WebAssembly build: the one every later DuckDB test
// uses. It opens the blocking build under node, from the files the pinned
// package ships, with no worker, no network and no file written. The files a
// test reads are handed over as bytes (registerFileBuffer), the way the browser
// hands them to the loader, so a query sees the same names in both places.
import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import {
  createDuckDB,
  NODE_RUNTIME,
  VoidLogger,
  type DuckDBBundles,
} from "@duckdb/duckdb-wasm/blocking";
import * as z from "zod";
import type { QueryStatement } from "./queries.ts";

/** One open database: its queries, the files it was given, and its end. */
export interface OpenDuckDB {
  /** The rows of a query, each as the JSON DuckDB writes for it (to_json), so a bigint, a struct or a list is plain data. */
  readonly rows: (sql: string) => Record<string, unknown>[];
  /** Runs one statement that returns no rows (a CREATE), the way the loader's connection does. */
  readonly exec: (sql: string) => void;
  /** Prepares one statement with ? parameters, the way a saved query is run. */
  readonly prepare: (sql: string) => QueryStatement;
  /** Hands the database one file's bytes under a name that read_json can open. */
  readonly register: (name: string, bytes: Uint8Array) => void;
  /** Registers every file below a folder, named by its path below it, and returns the names in path order. */
  readonly registerFolder: (dir: string) => string[];
  readonly close: () => void;
}

const require = createRequire(import.meta.url);

/** The folder the package ships its wasm modules and workers in. */
function dist(): string {
  return dirname(require.resolve("@duckdb/duckdb-wasm/dist/duckdb-eh.wasm"));
}

function bundles(): DuckDBBundles {
  const folder = dist();
  return {
    mvp: {
      mainModule: join(folder, "duckdb-mvp.wasm"),
      mainWorker: join(folder, "duckdb-node-mvp.worker.cjs"),
    },
    eh: {
      mainModule: join(folder, "duckdb-eh.wasm"),
      mainWorker: join(folder, "duckdb-node-eh.worker.cjs"),
    },
  };
}

/** Every file below a folder, as a path relative to it with forward slashes, in path order. */
function filesBelow(dir: string, prefix = ""): string[] {
  const found: string[] = [];
  for (const entry of readdirSync(join(dir, prefix), { withFileTypes: true })) {
    if (entry.isDirectory())
      found.push(...filesBelow(dir, `${prefix}${entry.name}/`));
    else if (entry.isFile()) found.push(`${prefix}${entry.name}`);
  }
  return found.sort();
}

const RowSchema = z.record(z.string(), z.unknown());

/** Opens an empty in-memory database under node. */
export async function openDuckDB(): Promise<OpenDuckDB> {
  const db = await createDuckDB(bundles(), new VoidLogger(), NODE_RUNTIME);
  await db.instantiate();
  const conn = db.connect();
  return {
    rows(sql) {
      // to_json turns each row into one JSON text, so no Arrow type reaches a test.
      const table = conn.query(
        `select to_json(q)::varchar as j from (${sql}) q`,
      );
      return table
        .toArray()
        .map((row) => RowSchema.parse(JSON.parse(String(row.j))));
    },
    exec(sql) {
      conn.query(sql);
    },
    prepare(sql) {
      return conn.prepare(sql);
    },
    register(name, bytes) {
      db.registerFileBuffer(name, bytes);
    },
    registerFolder(dir) {
      const names = filesBelow(dir);
      for (const name of names)
        db.registerFileBuffer(name, readFileSync(join(dir, name)));
      return names;
    },
    close() {
      // The blocking build has no worker to end: drop the files, close the
      // connection and reset the instance, and the wasm memory goes with it.
      db.dropFiles();
      conn.close();
      db.reset();
    },
  };
}
