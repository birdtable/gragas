// The node harness for DuckDB's WebAssembly build: the pinned release opens
// under node through the helper, and read_json reads the hand-made rule files
// (fixtures/rule-files, in the store's line format) into rows a query can use.
import { fileURLToPath } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { openDuckDB, type OpenDuckDB } from "./duckdb.ts";

const folder = fileURLToPath(
  new URL("./fixtures/rule-files/", import.meta.url),
);

// The columns of a rule line, in the writer's field order, so read_json takes
// every field by name and a field the line lacks or adds is an error, not a guess.
const ruleColumns = `{
  rule_id: 'VARCHAR', statement: 'VARCHAR', strength: 'VARCHAR', status: 'VARCHAR',
  origin: 'VARCHAR', definition: 'VARCHAR', pros: 'VARCHAR[]', cons: 'VARCHAR[]',
  decision: 'VARCHAR', replaced_by_rule_id: 'VARCHAR', tag_ids: 'VARCHAR[]',
  scope_ids: 'VARCHAR[]',
  exemptions: 'STRUCT(scope_id VARCHAR, reason VARCHAR, sources STRUCT(source_id VARCHAR, location VARCHAR, says VARCHAR)[])[]',
  sources: 'STRUCT(source_id VARCHAR, backs VARCHAR, location VARCHAR, says VARCHAR)[]',
  relations: 'STRUCT(rule_id VARCHAR, relation VARCHAR)[]'
}`;

const readRules = `read_json(['rules/ts/errors.jsonl', 'rules/web/structure.jsonl'], format = 'newline_delimited', columns = ${ruleColumns})`;

let db: OpenDuckDB;

beforeAll(async () => {
  db = await openDuckDB();
});

afterAll(() => {
  db.close();
});

describe("DuckDB under node", () => {
  it("is empty after clear: no table and no registered file is left", () => {
    db.register("left/behind.jsonl", new TextEncoder().encode('{"n":1}\n'));
    db.exec(
      "create table left_behind as select * from read_json('left/behind.jsonl')",
    );
    db.clear();
    expect(db.rows("select table_name from information_schema.tables")).toEqual(
      [],
    );
    expect(() =>
      db.rows("select * from read_json('left/behind.jsonl')"),
    ).toThrow();
  });

  it("is the release that ships DuckDB 1.4.3", () => {
    expect(db.rows("select version() as version")).toEqual([
      { version: "v1.4.3" },
    ]);
  });

  it("reads the hand-made rule lines with read_json and returns their rows", () => {
    const names = db.registerFolder(folder);
    expect(names).toContain("rules/ts/errors.jsonl");
    expect(
      db.rows(
        `select rule_id, status, strength, replaced_by_rule_id from ${readRules} order by rule_id`,
      ),
    ).toEqual([
      {
        rule_id: "ts.errors.1",
        status: "active",
        strength: "must",
        replaced_by_rule_id: null,
      },
      {
        rule_id: "ts.errors.2",
        status: "proposed",
        strength: "should",
        replaced_by_rule_id: null,
      },
      {
        rule_id: "web.structure.1",
        status: "active",
        strength: "must",
        replaced_by_rule_id: null,
      },
      {
        rule_id: "web.structure.9",
        status: "retired",
        strength: "may",
        replaced_by_rule_id: "web.structure.1",
      },
    ]);
  });

  it("splits the links a rule line owns, null where the rule has none", () => {
    db.registerFolder(folder);
    expect(
      db.rows(
        `select rule_id, unnest(tag_ids) as tag_id from ${readRules} where tag_ids is not null order by rule_id, tag_id`,
      ),
    ).toEqual([
      { rule_id: "ts.errors.1", tag_id: "lang-ts" },
      { rule_id: "ts.errors.2", tag_id: "lang-ts" },
      { rule_id: "web.structure.1", tag_id: "lang-ts" },
      { rule_id: "web.structure.1", tag_id: "web" },
    ]);
    expect(
      db.rows(
        `select rule_id, e.exemption.scope_id as scope_id, e.exemption.reason as reason
         from (select rule_id, unnest(exemptions) as exemption from ${readRules}) e`,
      ),
    ).toEqual([
      {
        rule_id: "ts.errors.1",
        scope_id: "explorer-tests",
        reason: "A test may assert on the raw thrown value.",
      },
    ]);
    expect(
      db.rows(
        `select rule_id from ${readRules} where scope_ids is null and exemptions is null and sources is null and relations is null order by rule_id`,
      ),
    ).toEqual([{ rule_id: "ts.errors.2" }, { rule_id: "web.structure.9" }]);
  });

  it("reads the table files the rules point at", () => {
    db.registerFolder(folder);
    expect(
      db.rows(
        `select s.scope_id, t.tag_id, t.is_excluded, g.dimension_id
         from read_json('tables/scope_tags.jsonl', format = 'newline_delimited', columns = {scope_id: 'VARCHAR', tag_id: 'VARCHAR', is_excluded: 'BOOLEAN'}) t
         join read_json('tables/scopes.jsonl', format = 'newline_delimited', columns = {scope_id: 'VARCHAR', description: 'VARCHAR'}) s using (scope_id)
         join read_json('tables/tags.jsonl', format = 'newline_delimited', columns = {tag_id: 'VARCHAR', dimension_id: 'VARCHAR', description: 'VARCHAR'}) g using (tag_id)
         where t.is_excluded
         order by s.scope_id, t.tag_id`,
      ),
    ).toEqual([
      {
        scope_id: "explorer-tests",
        tag_id: "web",
        is_excluded: true,
        dimension_id: "surface",
      },
    ]);
  });

  // The store's schema allows four statuses; this is the query a later test
  // runs to hold a rule file to them.
  const wrongStatus = (files: string): string =>
    `select rule_id, status from read_json(${files}, format = 'newline_delimited', columns = {rule_id: 'VARCHAR', status: 'VARCHAR'})
     where status not in ('active', 'proposed', 'trial', 'retired') order by rule_id`;

  it("finds a planted wrong row, and the hand-made lines have none", () => {
    db.registerFolder(folder);
    expect(
      db.rows(
        wrongStatus("['rules/ts/errors.jsonl', 'rules/web/structure.jsonl']"),
      ),
    ).toEqual([]);
    db.register(
      "planted/rules.jsonl",
      new TextEncoder().encode('{"rule_id":"ts.planted.1","status":"bogus"}\n'),
    );
    expect(db.rows(wrongStatus("'planted/rules.jsonl'"))).toEqual([
      { rule_id: "ts.planted.1", status: "bogus" },
    ]);
  });

  it("reads a line that is not json as an error, not a row", () => {
    db.register(
      "planted/torn.jsonl",
      new TextEncoder().encode('{"rule_id":\n'),
    );
    expect(() => db.rows(wrongStatus("'planted/torn.jsonl'"))).toThrow();
  });
});
