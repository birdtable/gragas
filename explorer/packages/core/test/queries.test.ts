// The engine's shared SQL on DuckDB 1.4.3: one set of table files, the views, and
// every shipped saved query with the rows it must give. The same files and rows
// are read on the engine's DuckDB by cmd/gragas/shared_sql_test.go.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import * as z from "zod";
import type { RuleFile } from "./loader.ts";
import type { LoaderConnection } from "./loader.ts";
import { makeStore, runSavedQuery } from "./queries.ts";
import { savedQueries } from "./shared-sql.gen.ts";
import { openDuckDB, type OpenDuckDB } from "./duckdb.ts";

const folder = fileURLToPath(
  new URL("./fixtures/shared-sql/", import.meta.url),
);

const cases = z
  .array(
    z.object({
      query: z.string(),
      params: z.record(
        z.string(),
        z.union([z.string(), z.boolean(), z.array(z.string())]),
      ),
      // The query says no order, so its rows are read by their first cell.
      unordered: z.boolean().optional(),
      rows: z.array(z.record(z.string(), z.unknown())),
    }),
  )
  .parse(JSON.parse(readFileSync(join(folder, "expected.json"), "utf8")));

const files: RuleFile[] = readdirSync(join(folder, "tables")).map((path) => ({
  path,
  bytes: readFileSync(join(folder, "tables", path)),
}));

let db: OpenDuckDB;
let connection: LoaderConnection;

// One opening for the file, which is the dear part; each store starts empty.
beforeAll(async () => {
  db = await openDuckDB();
  connection = { query: (sql) => db.exec(sql) };
});

afterAll(() => {
  db.close();
});

function make(given: readonly RuleFile[] = files): Promise<void> {
  return makeStore(
    { registerFileBuffer: (name, bytes) => db.register(name, bytes) },
    connection,
    given,
  );
}

// Every shipped query only reads, so their cases share one store.
describe("the shared SQL on 1.4.3, from one store", () => {
  beforeAll(async () => {
    db.clear();
    await make();
  });

  it("has the rows of every shipped query", () => {
    expect(cases.map((c) => c.query).sort()).toEqual(
      savedQueries.map((q) => q.name).sort(),
    );
  });

  it.each(cases)("$query gives its rows", async (c) => {
    const got = [...(await runSavedQuery(connection, c.query, c.params))];
    if (c.unordered === true) {
      got.sort((a, b) =>
        String(Object.values(a)[0]).localeCompare(String(Object.values(b)[0])),
      );
    }
    expect(got).toEqual(c.rows);
  });
});

describe("the shared SQL on 1.4.3", () => {
  beforeEach(() => {
    db.clear();
  });

  it("numbers the columns no line holds, from 1 in line order", async () => {
    await make();
    expect(
      db.rows(
        "select matcher_id, tag_id from tag_matchers order by matcher_id",
      ),
    ).toEqual([
      { matcher_id: 1, tag_id: "lang-ts" },
      { matcher_id: 2, tag_id: "web" },
      { matcher_id: 3, tag_id: "ts" },
      { matcher_id: 4, tag_id: "ui" },
    ]);
    expect(
      db.rows("select package_id, path from packages order by package_id"),
    ).toEqual([
      { package_id: 1, path: "." },
      { package_id: 2, path: "tools" },
    ]);
  });

  it("says the query's name and the engine's error when it fails", async () => {
    await make();
    await expect(
      runSavedQuery(connection, "broken", {}, [
        { name: "broken", sql: "SELECT nothing_here FROM rules" },
      ]),
    ).rejects.toThrow(/^saved query broken: .*nothing_here/s);
  });

  it("refuses a name no query has", async () => {
    await expect(runSavedQuery(connection, "no-such", {})).rejects.toThrow(
      "saved query no-such: no saved query has this name",
    );
  });

  it("refuses a file no table is read from", async () => {
    await expect(
      make([{ path: "rulez.jsonl", bytes: new Uint8Array() }]),
    ).rejects.toThrow("no table is read from rulez.jsonl");
  });
});
