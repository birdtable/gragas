// The loader on DuckDB 1.4.3 under node: the hand-made rule files go in as bytes,
// become tables through read_json, and a file_rules-style query reads them.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, afterEach, beforeAll, describe, expect, it } from "vitest";
import {
  loadRuleFiles,
  tableSql,
  type RuleFile,
  type TableSource,
} from "./loader.ts";
import { openDuckDB, type OpenDuckDB } from "./duckdb.ts";

const folder = fileURLToPath(
  new URL("./fixtures/rule-files/", import.meta.url),
);

function file(path: string): RuleFile {
  return { path, bytes: readFileSync(join(folder, path)) };
}

function text(path: string, content: string): RuleFile {
  return { path, bytes: new TextEncoder().encode(content) };
}

const ruleColumns = {
  rule_id: "VARCHAR",
  statement: "VARCHAR",
  strength: "VARCHAR",
  status: "VARCHAR",
  origin: "VARCHAR",
  definition: "VARCHAR",
  pros: "VARCHAR[]",
  cons: "VARCHAR[]",
  decision: "VARCHAR",
  replaced_by_rule_id: "VARCHAR",
  tag_ids: "VARCHAR[]",
  scope_ids: "VARCHAR[]",
};

const handMade: TableSource[] = [
  {
    table: "rules",
    files: [file("rules/ts/errors.jsonl"), file("rules/web/structure.jsonl")],
    columns: ruleColumns,
  },
  {
    table: "scopes",
    files: [file("tables/scopes.jsonl")],
    columns: { scope_id: "VARCHAR", description: "VARCHAR" },
  },
  {
    table: "tags",
    files: [file("tables/tags.jsonl")],
    columns: {
      tag_id: "VARCHAR",
      dimension_id: "VARCHAR",
      description: "VARCHAR",
    },
  },
  {
    table: "scope_tags",
    files: [file("tables/scope_tags.jsonl")],
    columns: { scope_id: "VARCHAR", tag_id: "VARCHAR", is_excluded: "BOOLEAN" },
  },
];

let db: OpenDuckDB;

function load(sources: readonly TableSource[]): Promise<readonly string[]> {
  return loadRuleFiles(
    { registerFileBuffer: (name, bytes) => db.register(name, bytes) },
    { query: (sql) => db.exec(sql) },
    sources,
  );
}

describe("loadRuleFiles", () => {
  // One opening, which is the dear part, and an empty database for each test.
  beforeAll(async () => {
    db = await openDuckDB();
  });

  afterEach(() => {
    db.clear();
  });

  afterAll(() => {
    db.close();
  });

  it("loads the hand-made rule files and answers a file_rules-style query", async () => {
    expect(db.rows("select version() as version")).toEqual([
      { version: "v1.4.3" },
    ]);
    expect(await load(handMade)).toEqual([
      "rules",
      "scopes",
      "tags",
      "scope_tags",
    ]);
    // The rules whose tags put them in scope, with the tag's dimension: the
    // shape of the explorer's files query (rule, scope, tag).
    expect(
      db.rows(
        `select r.rule_id, r.status, st.scope_id, g.dimension_id
         from rules r, unnest(r.tag_ids) as u(tag_id)
         join tags g on g.tag_id = u.tag_id
         join scope_tags st on st.tag_id = g.tag_id and not st.is_excluded
         where r.status = 'active'
         order by r.rule_id, st.scope_id`,
      ),
    ).toEqual([
      {
        rule_id: "ts.errors.1",
        status: "active",
        scope_id: "explorer",
        dimension_id: "language",
      },
      {
        rule_id: "ts.errors.1",
        status: "active",
        scope_id: "explorer-tests",
        dimension_id: "language",
      },
      {
        rule_id: "web.structure.1",
        status: "active",
        scope_id: "explorer",
        dimension_id: "language",
      },
      {
        rule_id: "web.structure.1",
        status: "active",
        scope_id: "explorer-tests",
        dimension_id: "language",
      },
    ]);
  });

  it("types the columns it is given, and a list column stays a list", async () => {
    await load(handMade);
    expect(
      db.rows(
        `select column_name, data_type from information_schema.columns where table_name = 'rules' and column_name in ('pros', 'rule_id') order by column_name`,
      ),
    ).toEqual([
      { column_name: "pros", data_type: "VARCHAR[]" },
      { column_name: "rule_id", data_type: "VARCHAR" },
    ]);
  });

  it("makes a table of a file with no line, with its columns", async () => {
    await load([
      {
        table: "scopes",
        files: [text("tables/empty.jsonl", "")],
        columns: { scope_id: "VARCHAR", description: "VARCHAR" },
      },
    ]);
    expect(db.rows("select count(*)::integer as n from scopes")).toEqual([
      { n: 0 },
    ]);
    expect(
      db.rows(
        `select column_name from information_schema.columns where table_name = 'scopes' order by ordinal_position`,
      ),
    ).toEqual([{ column_name: "scope_id" }, { column_name: "description" }]);
  });

  it("reads one table from several files", async () => {
    await load([
      {
        table: "rules",
        files: [
          file("rules/ts/errors.jsonl"),
          file("rules/web/structure.jsonl"),
        ],
        columns: ruleColumns,
      },
    ]);
    expect(db.rows("select count(*)::integer as n from rules")).toEqual([
      { n: 4 },
    ]);
  });

  it("names the table when a line is not json", async () => {
    const error = await load([
      {
        table: "scopes",
        files: [text("tables/torn.jsonl", '{"scope_id":\n')],
        columns: { scope_id: "VARCHAR" },
      },
    ]).catch((caught: unknown) => caught);
    if (!(error instanceof Error)) throw new Error("the load did not fail");
    expect(error.message).toBe("loader: table scopes did not load");
    expect(error.cause).toBeInstanceOf(Error);
  });

  it("refuses a file given twice, and registers nothing", async () => {
    const scopes = file("tables/scopes.jsonl");
    await expect(
      load([
        { table: "a", files: [scopes] },
        { table: "b", files: [scopes] },
      ]),
    ).rejects.toThrow("the file tables/scopes.jsonl is given twice");
    expect(() => db.exec("select * from a")).toThrow();
  });
});

describe("tableSql", () => {
  const scopes = file("tables/scopes.jsonl");

  it("reads through read_json as newline-delimited, and quotes every path", () => {
    expect(
      tableSql({
        table: "scopes",
        files: [text("it's.jsonl", "")],
        columns: { scope_id: "VARCHAR" },
      }),
    ).toBe(
      "CREATE OR REPLACE TABLE scopes AS SELECT * FROM read_json(['it''s.jsonl'], format = 'newline_delimited', columns = {'scope_id': 'VARCHAR'})",
    );
  });

  it("refuses a table name that is not a lowercase name", () => {
    expect(() => tableSql({ table: "scopes; drop", files: [scopes] })).toThrow(
      "is not a lowercase name",
    );
  });

  it("refuses a column name or type that could carry SQL", () => {
    expect(() =>
      tableSql({ table: "a", files: [scopes], columns: { "x y": "VARCHAR" } }),
    ).toThrow("is not a lowercase name");
    expect(() =>
      tableSql({
        table: "a",
        files: [scopes],
        columns: { x: "VARCHAR'}) ; --" },
      }),
    ).toThrow("has the type");
    expect(() =>
      tableSql({ table: "a", files: [scopes], columns: {} }),
    ).toThrow("names no column");
  });

  it("refuses a table with no file", () => {
    expect(() => tableSql({ table: "a", files: [] })).toThrow("has no file");
  });
});
