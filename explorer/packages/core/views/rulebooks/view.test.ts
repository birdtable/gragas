// The rulebooks view's selectors over the fixture's rows, in node: the chain
// with its pins, the imports by part, the counts of the rule map, governance and
// licences per kind; and, by absence, no list of projects that pin the chain and
// no withdrawn list.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { FieldListSchema, recordReads, unlisted } from "@gragas/contract";
import { describe, expect, it } from "vitest";
import { bundleOf, rowsOf } from "../../test/rows.ts";
import { ruleMapRows, rulebooksView } from "./selectors.ts";

const bundle = bundleOf();
const rows = rowsOf(bundle).rows;
const view = rulebooksView(rows);

describe("the fixture overlay", () => {
  it("shows the parent, the overlay and the import with their pins", () => {
    expect(view?.chain.map((b) => [b.role, b.name, b.version])).toEqual([
      ["parent", "fixture-parent", "0.9.0"],
      ["this", "fixture-base", "1.2.0"],
      ["import", "fixture-other", "0.3.0"],
    ]);
    expect(view?.kind).toBe("overlay");
  });

  it("lists the import with the parts it took, joined by its rulebook", () => {
    expect(view?.imports).toEqual([
      {
        rulebook: "fixture-other",
        version: "0.3.0",
        parts: ["ui"],
        contentHash: bundle.identity.imports[0]?.content_hash,
      },
    ]);
    const two = rulebooksView({
      ...rows,
      imports: ["a", "b"].map((rulebook) => ({
        rulebook,
        version: "1.0.0",
        content_hash: "h",
      })),
      "import-parts": [
        { rulebook: "b", part: "go" },
        { rulebook: "b", part: "sql" },
      ],
    });
    expect(two?.imports.map((i) => i.parts)).toEqual([[], ["go", "sql"]]);
  });

  it("counts the rule map as kept, tighter, weaker, gone and new", () => {
    expect(ruleMapRows(bundle.rule_map)).toEqual([
      {
        rulebook: "fixture-other",
        kept: 1,
        tighter: 1,
        weaker: 1,
        gone: 1,
        new: 0,
        arrived: 3,
        left: 4,
      },
    ]);
  });

  it("states governance and the licence of each kind, a dash for one not recorded", () => {
    expect(view?.governance).toEqual({
      contribution: "proposals",
      decisionRequired: true,
      trialReleases: 2,
      reviewDays: 180,
    });
    expect(view?.licences).toEqual([
      { kind: "rules", licence: { kind: "value", value: "CC-BY-4.0" } },
      { kind: "checker-code", licence: { kind: "value", value: "Apache-2.0" } },
      { kind: "presets", licence: { kind: "value", value: "MIT" } },
    ]);
    const bare = rulebooksView({
      ...rows,
      identity: rows.identity.map((i) => ({ ...i, licence_presets: "" })),
    });
    expect(bare?.licences[2]?.licence).toEqual({
      kind: "dash",
      reason: "absent.none-recorded",
    });
  });
});

describe("a rulebook with nothing to chain", () => {
  it("shows itself alone, with no parent and no import", () => {
    const alone = rulebooksView({
      ...rows,
      extends: [],
      imports: [],
      "import-parts": [],
    });
    expect(alone?.chain).toEqual([
      { role: "this", name: "fixture-base", version: "1.2.0", parts: null },
    ]);
    expect(alone?.imports).toEqual([]);
    expect(ruleMapRows([])).toEqual([]);
  });

  it("is no view at all when the rows name no rulebook", () => {
    expect(rulebooksView({ ...rows, identity: [] })).toBeNull();
  });
});

describe("what the view does not show", () => {
  it("lists no project that pins the chain and no withdrawn list: asserted by absence", () => {
    const names = JSON.stringify(view).toLowerCase();
    for (const word of [
      "project",
      "pinned",
      "pinnedby",
      "withdrawn",
      "revoked",
    ]) {
      expect(names).not.toContain(word);
    }
    expect(Object.keys(view ?? {}).sort()).toEqual([
      "chain",
      "governance",
      "imports",
      "kind",
      "licences",
      "name",
      "version",
    ]);
  });

  it("takes only the rule map from the bundle, and only fields the list names", () => {
    const recorder = recordReads(bundle);
    ruleMapRows(recorder.value.rule_map);
    const reads = recorder.reads();
    expect(reads.length).toBeGreaterThan(3);
    const list = FieldListSchema.parse(
      JSON.parse(
        readFileSync(
          fileURLToPath(
            new URL("../../../../contract/fields.json", import.meta.url),
          ),
          "utf8",
        ),
      ),
    );
    expect(unlisted(list, "rulebooks", "bundle", reads)).toEqual([]);
  });
});
