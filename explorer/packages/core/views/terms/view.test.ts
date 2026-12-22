// The terms view's selectors over the rows made from the fixture bundle, in
// node: every term with its literal and definition as the rows state them; the
// rules that use a term joined by id.
import { BundleDocument, parse } from "@gragas/contract";
import { describe, expect, it } from "vitest";
import { documents, type Bundle } from "../../test/support.ts";
import { termsUsedBy } from "../../selectors/index.ts";
import { rowsOf } from "./fixture.ts";
import { termsView } from "./selectors.ts";

function fixture(): Bundle {
  const parsed = parse(BundleDocument, documents().get("bundle"));
  if (parsed.status !== "ok") throw new Error("the fixture must parse");
  return parsed.value;
}

const bundle = fixture();
const rows = rowsOf(bundle);
const row = (
  view: ReturnType<typeof termsView>,
  slug: string,
): ReturnType<typeof termsView>["rows"][number] | undefined =>
  view.rows.find((r) => r.slug === slug);

describe("the terms", () => {
  const view = termsView(rows);

  it("lists every term of the rows, in the rows' order", () => {
    expect(view.rows.map((r) => r.slug)).toEqual(
      rows.rows.terms.map((t) => t.slug),
    );
    expect(view.rows.length).toBeGreaterThan(0);
  });

  it("states each term's definition and literal as the rows do", () => {
    expect(view.language).toBe(bundle.identity.language);
    for (const term of rows.rows.terms) {
      const r = row(view, term.slug);
      expect(r?.definition).toBe(term.definition);
      expect(r?.literal).toEqual(
        term.literal === ""
          ? { kind: "dash", reason: "absent.none-recorded" }
          : { kind: "value", value: term.literal },
      );
    }
  });

  it("gives a term with no literal a dash that says so, never an empty string", () => {
    expect(row(view, "wrap")?.literal).toEqual({
      kind: "dash",
      reason: "absent.none-recorded",
    });
    expect(row(view, "gate")?.literal).toEqual({
      kind: "value",
      value: "make check",
    });
  });
});

describe("the rules that use a term", () => {
  const view = termsView(rows);

  it("joins by id: a listed rule exists and says the term in its statement or reasoning", () => {
    const byId = new Map(bundle.rules.map((r) => [r.id, r]));
    for (const r of view.rows) {
      for (const id of r.usedBy) {
        const rule = byId.get(id);
        expect(rule).toBeDefined();
        const prose = `${rule?.statement ?? ""} ${rule?.reasoning ?? ""}`;
        expect(prose.toLowerCase()).toContain(
          r.slug.replace(/-/g, " ").toLowerCase(),
        );
      }
    }
  });

  it("names the rule whose statement uses 'wrap'", () => {
    expect(row(view, "wrap")?.usedBy).toContain("go.errors.1");
  });

  it("searches nothing beyond the rows: a term the rules never say has no user", () => {
    const alone = termsView({
      ...rows,
      rows: { ...rows.rows, "rule-prose": [] },
    });
    expect(alone.rows.every((r) => r.usedBy.length === 0)).toBe(true);
  });
});

describe("the terms a rule uses (gragas#1685, line 1)", () => {
  it("are the terms whose users name the rule, read from the other side", () => {
    const view = termsView(rows);
    for (const rule of bundle.rules) {
      const fromTerms = view.rows
        .filter((r) => r.usedBy.includes(rule.id))
        .map((r) => r.slug);
      expect(termsUsedBy(rows.rows, rule.id)).toEqual(fromTerms);
    }
  });

  it("is empty for a rule the rows do not hold", () => {
    expect(termsUsedBy(rows.rows, "no.such.rule")).toEqual([]);
  });
});
