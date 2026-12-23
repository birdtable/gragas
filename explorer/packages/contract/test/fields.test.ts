// The consumer-driven field list, held both ways (arch.ports.7):
// a listed field the schema lacks fails, a field a view reads that the list
// does not name fails, and a schema field no view reads is fine.
// Holds part of web.structure.11.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { fixtureDocuments } from "../src/fixtures/index.js";
import {
  FieldListSchema,
  type FieldList,
  PlanDocument,
  documentNames,
  documents,
  explorerReads,
  fieldExists,
  missingFromSchema,
  parse,
  recordReads,
  unlisted,
} from "../src/main.js";

const listed = FieldListSchema.parse(
  JSON.parse(
    readFileSync(
      fileURLToPath(new URL("../../../contract/fields.json", import.meta.url)),
      "utf8",
    ),
  ),
);

const row = (fields: readonly string[]): Listed =>
  FieldListSchema.parse({
    views: [{ view: "rules", reads: [{ document: "plan", fields }] }],
  });
type Listed = FieldList;

describe("explorer/contract/fields.json", () => {
  it("parses, and every field it lists is in the schema", () => {
    expect(missingFromSchema(listed)).toEqual([]);
  });

  it("holds against the generated reads of the explorer, which are all in the schema", () => {
    for (const [key, fields] of Object.entries(explorerReads)) {
      const name = z.enum(documentNames).parse(key);
      for (const field of fields) {
        expect({
          name,
          field,
          found: fieldExists(documents[name], field),
        }).toEqual({
          name,
          field,
          found: true,
        });
      }
    }
  });
});

describe("a listed field the schema lacks", () => {
  it("fails: a row naming a field that was never there", () => {
    const problems = missingFromSchema(
      row(["plan.changes[].entity", "plan.changes[].no_such_field"]),
    );
    expect(problems).toEqual([
      {
        view: "rules",
        document: "plan",
        field: "plan.changes[].no_such_field",
      },
    ]);
  });

  it("fails: a schema change that drops a field a row names", () => {
    const list = row(["plan.command", "contract"]);
    expect(missingFromSchema(list)).toEqual([]);
    const dropped = {
      ...documents,
      plan: PlanDocument.omit({ contract: true }),
    };
    expect(missingFromSchema(list, dropped)).toEqual([
      { view: "rules", document: "plan", field: "contract" },
    ]);
  });
});

describe("a field a view reads that the list does not name", () => {
  const fixtures = fixtureDocuments();
  const read = parse(PlanDocument, fixtures.get("plan"));

  it("is recorded as the list's own spelling of the path", () => {
    if (read.status !== "ok") throw new Error("the fixture plan must parse");
    const recorder = recordReads(read.value);
    expect(recorder.reads()).toEqual([]);
    for (const change of recorder.value.plan.changes) void change.entity;
    void recorder.value.plan.command;
    for (const action of recorder.value.plan.consumer_actions) void action;
    expect(recorder.reads()).toEqual([
      "plan.changes[].entity",
      "plan.command",
      "plan.consumer_actions[]",
    ]);
  });

  it("fails when the row leaves it out, and passes when the row names it", () => {
    if (read.status !== "ok") throw new Error("the fixture plan must parse");
    const recorder = recordReads(read.value);
    for (const change of recorder.value.plan.changes) {
      void change.entity;
      void change.what;
    }
    const reads = recorder.reads();
    const one = row(["plan.changes[].entity"]);
    const both = row(["plan.changes[].entity", "plan.changes[].what"]);
    expect(unlisted(one, "rules", "plan", reads)).toEqual([
      { view: "rules", document: "plan", field: "plan.changes[].what" },
    ]);
    expect(unlisted(both, "rules", "plan", reads)).toEqual([]);
    expect(unlisted(one, "another view", "plan", reads)).toHaveLength(2);
  });
});

describe("a schema field no view reads", () => {
  it("is not an error", () => {
    expect(missingFromSchema(row(["contract"]))).toEqual([]);
    expect(fieldExists(PlanDocument, "plan.changes[].what")).toBe(true);
    expect(fieldExists(PlanDocument, "plan.changes[].whats")).toBe(false);
  });
});
