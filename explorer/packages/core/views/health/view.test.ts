// The health view's selectors over the fixture release, in node:
// the seven numbers as the release computed them, in S29's order; the two sets
// of an overlay with the missing one a dash that cites the contract gap; the
// proof pass rate's honest counts; the changes of the release from the
// changelog; and, by absence, no number that the release does not hold.
import { HealthNumbersReason } from "@gragas/contract";
import { describe, expect, it } from "vitest";
import { rowsOf } from "../../test/rows.ts";
import { createSay } from "../../messages/index.ts";
import {
  healthNames,
  healthView,
  healthViews,
  reasonKeys,
} from "./model/selectors.ts";

const page = rowsOf();
const view = healthView(page);

describe("the fixture overlay", () => {
  it("has the own set with the seven numbers in the order of S29", () => {
    const own = view.sets.find((s) => s.role === "own");
    expect(own?.tiles.kind).toBe("value");
    const tiles = own?.tiles.kind === "value" ? own.tiles.value : [];
    expect(tiles.map((t) => t.name)).toEqual([...healthNames]);
    expect(tiles.map((t) => t.value)).toEqual(
      [0.8462, 1, 0.75, 0.2727, 1, 11, 1].map((value) => ({
        kind: "value",
        value,
      })),
    );
  });

  it("labels two sets, the second a dash that cites the contract gap", () => {
    expect(view.sets.map((s) => s.role)).toEqual(["own", "resolved"]);
    expect(view.sets[1]?.tiles).toEqual({
      kind: "dash",
      reason: "absent.contract-gap",
    });
  });

  it("states the proof pass rate with how many ran and how many did not", () => {
    const own = view.sets[0]?.tiles;
    const rate =
      own?.kind === "value"
        ? own.value.find((t) => t.name === "proof-pass-rate")
        : undefined;
    expect(rate?.proof).toEqual({
      kind: "value",
      value: { ran: 4, passed: 3, notRun: 13 },
    });
  });

  it("shows no change against the previous release as a dash", () => {
    const own = view.sets[0]?.tiles;
    const changes = own?.kind === "value" ? own.value.map((t) => t.change) : [];
    expect(changes).toHaveLength(7);
    for (const c of changes) {
      expect(c).toEqual({ kind: "dash", reason: "absent.contract-gap" });
    }
  });

  it("counts the changes of this release and names the one before it", () => {
    expect(view.changes.release).toBe("1.2.0");
    expect(view.changes.previous).toEqual({ kind: "value", value: "1.1.0" });
    const entries = page.documents.changelog.find(
      (c) => c.version === "1.2.0",
    )?.entries;
    if (entries === undefined) throw new Error("the fixture holds 1.2.0");
    expect(view.changes.total).toBe(entries.length);
    expect(view.changes.byKind.reduce((n, c) => n + c.count, 0)).toBe(
      entries.length,
    );
  });
});

describe("a base rulebook", () => {
  it("has one set and no second set to dash", () => {
    const identity = page.rows.identity.map((i) => ({ ...i, kind: "base" }));
    const base = healthView({ ...page, rows: { ...page.rows, identity } });
    expect(base.sets.map((s) => s.role)).toEqual(["own"]);
  });
});

describe("a number the release has no value for", () => {
  const held = (
    name: string,
    value: number | null,
    reason: string,
  ): ReturnType<typeof healthView> => {
    const health = page.documents.health.map((n) =>
      n.name === name ? { ...n, value, reason } : n,
    );
    return healthView({
      ...page,
      documents: { ...page.documents, health },
    });
  };
  const tile = (seen: ReturnType<typeof healthView>, name: string): unknown => {
    const own = seen.sets[0]?.tiles;
    return own?.kind === "value"
      ? own.value.find((t) => t.name === name)?.value
      : undefined;
  };

  it("is a dash with the release's reason, never a 0", () => {
    for (const why of HealthNumbersReason.options) {
      expect(
        tile(held("review-currency", null, why), "review-currency"),
      ).toEqual({ kind: "dash", reason: reasonKeys[why] });
    }
  });

  it("is not a number whose value is 0", () => {
    expect(tile(held("rules-held", 0, ""), "rules-held")).toEqual({
      kind: "value",
      value: 0,
    });
  });

  it("is none recorded for a reason the contract does not name", () => {
    expect(
      tile(held("rules-held", null, "no such reason"), "rules-held"),
    ).toEqual({ kind: "dash", reason: "absent.none-recorded" });
  });

  it("has words of its own for each reason", () => {
    const say = createSay("en");
    const words = Object.values(reasonKeys).map((key) => say(key));
    expect(new Set(words).size).toBe(HealthNumbersReason.options.length);
  });
});

describe("the release's own words", () => {
  it("shows no number the release does not hold", () => {
    const held = new Set(page.documents.health.map((n) => n.value));
    const shown = view.sets
      .flatMap((s) => (s.tiles.kind === "value" ? s.tiles.value : []))
      .flatMap((t) => (t.value.kind === "value" ? [t.value.value] : []));
    expect(shown.filter((v) => !held.has(v))).toEqual([]);
  });
});

describe("healthViews", () => {
  it("gives each rulebook of several its own numbers", () => {
    const books = ["first", "second"];
    const views = healthViews({
      ...page,
      rows: {
        ...page.rows,
        releases: books.map((rulebook) => ({ rulebook, version: "1.0.0" })),
      },
      documents: {
        ...page.documents,
        health: books.map((rulebook, value) => ({
          rulebook,
          name: "rules-held",
          value,
          reason: "",
        })),
      },
    });
    const held = views.map(({ rulebook, view }) => {
      const tiles = view.sets[0]?.tiles;
      const tile =
        tiles?.kind === "value"
          ? tiles.value.find((t) => t.name === "rules-held")
          : undefined;
      return [rulebook, tile?.value];
    });
    expect(held).toEqual([
      ["first", { kind: "value", value: 0 }],
      ["second", { kind: "value", value: 1 }],
    ]);
  });
});
