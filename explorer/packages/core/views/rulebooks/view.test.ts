// The rulebooks view's selectors over the fixture's rows, in node: the chain
// with its pins and fingerprints, the counts of the rule map, governance and
// licences per kind; and, by absence, no list of projects that pin the chain and
// no withdrawn list.
import { describe, expect, it } from "vitest";
import { rowsOf } from "../../test/rows.ts";
import { ruleMapRows, rulebooksView } from "./model/selectors.ts";

const { rows, documents } = rowsOf();
const view = rulebooksView(rows);

describe("the fixture rulebook on a base", () => {
  it("shows the layers, the base and the rulebook on it with their pins and fingerprints", () => {
    expect(view?.chain.map((b) => [b.role, b.name, b.version])).toEqual([
      ["layer", "fixture-root", "0.3.0"],
      ["base", "fixture-parent", "0.9.0"],
      ["this", "fixture-base", "1.2.0"],
    ]);
    expect(view?.chain.map((b) => b.fingerprint)).toEqual([
      rows.bases[0]?.fingerprint,
      rows.base[0]?.fingerprint,
      null,
    ]);
    expect(view?.kind).toBe("companion");
  });

  it("shows a base whose layers are not written yet, with no fingerprint where none is", () => {
    const fresh = rulebooksView({
      ...rows,
      base: [{ rulebook: "a", version: "1.0.0", fingerprint: "" }],
      bases: [],
    });
    expect(fresh?.chain.map((b) => [b.role, b.name, b.fingerprint])).toEqual([
      ["base", "a", null],
      ["this", "fixture-base", null],
    ]);
  });

  it("counts the rule map as kept, tighter, weaker, gone and new", () => {
    expect(ruleMapRows(documents.rule_maps)).toEqual([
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
  it("shows itself alone, with no base", () => {
    const alone = rulebooksView({
      ...rows,
      base: [],
      bases: [],
    });
    expect(alone?.chain).toEqual([
      {
        role: "this",
        name: "fixture-base",
        version: "1.2.0",
        fingerprint: null,
      },
    ]);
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
      "kind",
      "licences",
      "name",
      "version",
    ]);
  });
});
