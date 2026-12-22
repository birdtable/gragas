// The engine's shared SQL on DuckDB 1.4.3: one set of table files, the views, and
// every shipped saved query with the rows it must give. The same files and rows
// are read on the engine's DuckDB by cmd/gragas/shared_sql_test.go.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import * as z from "zod";
import type { RuleFile } from "./loader.ts";
import { makeStore, runSavedQuery, type QueryConnection } from "./queries.ts";
import { savedQueries } from "./shared-sql.gen.ts";
import { openDuckDB, type OpenDuckDB } from "./duckdb.ts";

const at = (path: string): string =>
  fileURLToPath(new URL(path, import.meta.url));

const CasesSchema = z.array(
  z.object({
    query: z.string(),
    params: z.array(z.string()),
    rows: z.array(z.record(z.string(), z.unknown())),
  }),
);

function tableFiles(folder: string): RuleFile[] {
  return readdirSync(folder).map((path) => ({
    path,
    bytes: readFileSync(join(folder, path)),
  }));
}

function expected(fixture: string): z.infer<typeof CasesSchema> {
  const path = at(`./fixtures/${fixture}/expected.json`);
  return CasesSchema.parse(JSON.parse(readFileSync(path, "utf8")));
}

// The hand-made tables, which also hold a proposed rule, and the engine's
// release fixture under hand-made project facts.
const sets = [
  {
    set: "the hand-made tables",
    cases: expected("shared-sql"),
    files: tableFiles(at("./fixtures/shared-sql/tables")),
  },
  {
    set: "the release folder",
    cases: expected("release-sql"),
    files: [
      ...tableFiles(
        at("../../../../internal/core/release/testdata/folder/1.0.0"),
      ),
      ...tableFiles(at("./fixtures/release-sql/tables")),
    ],
  },
];
const files = sets[0]?.files ?? [];

let db: OpenDuckDB;
let connection: QueryConnection;

beforeEach(async () => {
  db = await openDuckDB();
  connection = {
    query: (sql) => db.exec(sql),
    prepare: (sql) => db.prepare(sql),
  };
});

afterEach(() => {
  db.close();
});

function make(given: readonly RuleFile[] = files): Promise<void> {
  return makeStore(
    { registerFileBuffer: (name, bytes) => db.register(name, bytes) },
    connection,
    given,
  );
}

describe("the shared SQL on 1.4.3", () => {
  describe.each(sets)("over $set", ({ cases, files: given }) => {
    it("has the rows of every shipped query", () => {
      expect(cases.map((c) => c.query).sort()).toEqual(
        savedQueries.map((q) => q.name).sort(),
      );
    });

    it.each(cases)("$query gives its rows", async ({ query, params, rows }) => {
      await make(given);
      expect(await runSavedQuery(connection, query, params)).toEqual(rows);
    });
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
      runSavedQuery(
        connection,
        "broken",
        [],
        [{ name: "broken", sql: "SELECT nothing_here FROM rules" }],
      ),
    ).rejects.toThrow(/^saved query broken: .*nothing_here/s);
  });

  it("refuses a name no query has", async () => {
    await expect(runSavedQuery(connection, "no-such", [])).rejects.toThrow(
      "saved query no-such: no saved query has this name",
    );
  });

  it("refuses a file no table is read from", async () => {
    await expect(
      make([{ path: "rulez.jsonl", bytes: new Uint8Array() }]),
    ).rejects.toThrow("no table is read from rulez.jsonl");
  });
});
