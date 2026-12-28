// The attention view's selectors over the fixture release, in node:
// the seven kinds and what puts a rule in each, the clock moving a rule into
// "overdue", the absence of "high override rate", the further lists, the clock
// function.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { dayStart, setClock, today } from "../../data/index.ts";
import * as z from "zod";
import manifestText from "../../../../../internal/host/assets/contract/fixture/rendering-manifest.json?raw";
import { keepRules } from "../../test/rows.ts";
import { rowsOf, earlyDay, lateDay } from "./fixture.ts";
import {
  attentionKinds,
  attentionView,
  type AttentionGroup,
  type AttentionView,
  type Filters,
} from "./model/selectors.ts";

const page = rowsOf();
type Page = typeof page;

/** The fixture with the governance's row changed. */
function governed(change: {
  decision_required?: boolean;
  trial_releases?: number;
}): Page {
  return {
    ...page,
    rows: {
      ...page.rows,
      rulebook: page.rows.rulebook.map((r) => ({ ...r, ...change })),
      identity: page.rows.identity.map((r) => ({ ...r, ...change })),
    },
  };
}

// The view of a page, by its rows as the page's queries give them.
function viewOf(of: Page, today: string, filters?: Filters): AttentionView {
  return attentionView(of.rows, today, filters);
}

const early = viewOf(page, earlyDay);

const lackingDecision = (view: AttentionView): string[] =>
  view.groups
    .find((g) => g.kind === "missing")
    ?.items.filter((i) => i.missing.includes("decision"))
    .map((i) => i.rule) ?? [];

const rulesOf = (view: AttentionView, kind: string): string[] =>
  view.groups.find((g) => g.kind === kind)?.items.map((i) => i.rule) ?? [];

describe("the seven kinds", () => {
  it("are one group each, in the order the page draws them", () => {
    expect(early.groups.map((g) => g.kind)).toEqual([...attentionKinds]);
    expect(attentionKinds).toHaveLength(7);
  });

  it("put every rule with the unproven mark under unproven", () => {
    expect(rulesOf(early, "unproven")).toEqual([
      "base.errors.1",
      "base.errors.2",
      "base.naming.1",
      "base.targets.1",
      "base.targets.2",
      "go.errors.3",
      "go.layout.2",
      "go.layout.3",
    ]);
  });

  it("put every rule with the blocked mark under blocked", () => {
    expect(rulesOf(early, "blocked")).toEqual(["go.errors.1", "go.layout.2"]);
  });

  it("list what a rule lacks: a pair, a source, a decision", () => {
    const missing = new Map(
      early.groups
        .find((g) => g.kind === "missing")
        ?.items.map((i) => [i.rule, i.missing]),
    );
    expect(missing.get("base.targets.1")).toEqual(["source", "decision"]);
    expect(missing.get("go.layout.2")).toEqual(["pair", "source", "decision"]);
    expect(missing.get("go.layout.1")).toEqual(["decision"]);
    expect(missing.has("go.errors.1")).toBe(false);
  });

  it("hold under missing decision exactly the rules the Go listing holds", () => {
    const listed: unknown = JSON.parse(
      readFileSync(
        fileURLToPath(
          new URL(
            "../../../../contract/go-missing-decision.json",
            import.meta.url,
          ),
        ),
        "utf8",
      ),
    );
    expect(lackingDecision(early)).toEqual(listed);
    expect(lackingDecision(early).length).toBeGreaterThan(0);
  });

  it("ask for no decision when the governance asks for none", () => {
    const relaxed = governed({ decision_required: false });
    expect(lackingDecision(viewOf(relaxed, earlyDay))).toEqual([]);
  });

  it("do not list a retired rule, and ask for a pair from a may only once it is bound", () => {
    expect(
      early.groups.flatMap((g) => g.items.map((i) => i.rule)),
    ).not.toContain("base.naming.2");
    const other = <T extends { id: string }>(x: T): boolean =>
      x.id !== "base.naming.1";
    const unbound = {
      ...page,
      rows: {
        ...page.rows,
        bindings: page.rows.bindings.filter(other),
        "rule-bindings": page.rows["rule-bindings"].filter(other),
        "rule-tools": page.rows["rule-tools"].filter(other),
        "coverage-entries": page.rows["coverage-entries"].filter(other),
      },
    };
    const listed = early.groups
      .find((g) => g.kind === "missing")
      ?.items.find((i) => i.rule === "base.naming.1");
    expect(listed?.missing).toEqual(["pair", "decision"]);
    const items = viewOf(unbound, earlyDay).groups.find(
      (g) => g.kind === "missing",
    )?.items;
    expect(items?.find((i) => i.rule === "base.naming.1")?.missing).toEqual([
      "decision",
    ]);
  });

  it("count a rule once however many kinds it is in", () => {
    expect(early.itemCount).toBe(23);
    expect(early.ruleCount).toBe(14);
  });

  it("give an item its owner, or a dash with its reason", () => {
    const item = early.groups
      .find((g) => g.kind === "missing")
      ?.items.find((i) => i.rule === "go.errors.2");
    expect(item?.owners).toEqual({
      kind: "dash",
      reason: "absent.none-recorded",
    });
    const owned = early.groups
      .find((g) => g.kind === "blocked")
      ?.items.find((i) => i.rule === "go.errors.1");
    expect(owned?.owners).toEqual({ kind: "value", value: ["alex"] });
  });
});

describe("the clock", () => {
  it("moves a rule into overdue when the day passes its review-by", () => {
    expect(rulesOf(early, "overdue")).toEqual([]);
    const late = viewOf(page, lateDay);
    expect(rulesOf(late, "overdue")).toContain("go.layout.1");
    expect(rulesOf(late, "overdue")).toHaveLength(11);
    const item = late.groups
      .find((g) => g.kind === "overdue")
      ?.items.find((i) => i.rule === "go.layout.1");
    expect(item?.date).toEqual({ kind: "value", value: "2027-03-01" });
  });

  it("does not call the day of the review-by overdue", () => {
    expect(rulesOf(viewOf(page, "2027-03-01"), "overdue")).toEqual([]);
  });

  it("moves a planned rule past its zero-by", () => {
    expect(rulesOf(viewOf(page, "2027-06-01"), "past-zero-by")).toEqual([]);
    expect(rulesOf(viewOf(page, "2027-06-02"), "past-zero-by")).toEqual([
      "go.errors.3",
    ]);
  });

  it("reads the same list from the same rows and day", () => {
    expect(viewOf(page, lateDay)).toEqual(viewOf(page, lateDay));
  });

  it("is one function a test replaces, and puts back", () => {
    const restore = setClock(() => Date.parse("2027-05-05T23:59:59Z"));
    try {
      expect(today()).toBe("2027-05-05");
      expect(rulesOf(viewOf(page, today()), "overdue")).toHaveLength(11);
    } finally {
      restore();
    }
    expect(today()).toBe(new Date(Date.now()).toISOString().slice(0, 10));
    expect(dayStart("2027-05-05")).toBe(Date.parse("2027-05-05T00:00:00Z"));
  });
});

describe("a trial past its window", () => {
  // go.errors.3 has shipped once and went on trial on 2026-11-03.
  const tight = governed({ trial_releases: 1 });
  type Entry = Page["rows"]["rule-history"][number];
  const trialEntry = (made_at: string, number = 11): Entry => ({
    id: "go.errors.3",
    number,
    kind: "promote",
    made_at,
    who: "alex",
    plan: "",
    decision: "",
    status_after: "trial",
  });
  const withEntries = (...entries: Entry[]): Page => ({
    ...tight,
    rows: {
      ...tight.rows,
      "rule-history": [
        ...tight.rows["rule-history"].filter((e) => e.id !== "go.errors.3"),
        ...entries,
      ],
    },
  });
  const overrun = (of: Page, day: string): string[] =>
    rulesOf(viewOf(of, day), "trial-overrun");

  it("has shipped in the releases the governance allows and run for 30 days", () => {
    const view = viewOf(tight, "2026-12-20");
    expect(rulesOf(view, "trial-overrun")).toEqual(["go.errors.3"]);
    expect(
      view.groups.find((g) => g.kind === "trial-overrun")?.items[0]?.trial,
    ).toEqual({
      shipped: 1,
      allowed: 1,
    });
  });

  it("is none before the releases, however long it has run", () => {
    expect(overrun(page, "2027-04-01")).toEqual([]);
  });

  it("is none with the releases reached and too few days", () => {
    expect(overrun(tight, earlyDay)).toEqual([]);
  });

  it("counts the 30th day after the first trial entry", () => {
    expect(overrun(tight, "2026-12-02")).toEqual([]);
    expect(overrun(tight, "2026-12-03")).toEqual(["go.errors.3"]);
  });

  it("counts from the earliest trial entry, whatever its number", () => {
    const later = trialEntry("2026-12-01T09:00:00Z", 11);
    const earlier = trialEntry("2026-11-03T09:00:00Z", 14);
    expect(overrun(withEntries(later, earlier), "2026-12-03")).toEqual([
      "go.errors.3",
    ]);
    expect(overrun(withEntries(later), "2026-12-03")).toEqual([]);
  });

  it("goes by the releases alone with no trial entry", () => {
    expect(overrun(withEntries(), earlyDay)).toEqual(["go.errors.3"]);
  });

  it("goes by the releases alone where the entry's time cannot be read", () => {
    const unreadable = withEntries(trialEntry("a while ago"));
    expect(overrun(unreadable, earlyDay)).toEqual(["go.errors.3"]);
  });

  it("goes by the releases alone where any entry's time cannot be told", () => {
    const young = trialEntry("2026-11-03T09:00:00Z");
    for (const other of ["a while ago", "2026-11-23T09:00:00Z"]) {
      const both = withEntries(young, trialEntry(other, 12));
      expect(overrun(both, earlyDay)).toEqual(["go.errors.3"]);
    }
  });

  it("goes by the releases alone where the entry lies after today", () => {
    const ahead = withEntries(trialEntry("2026-11-23T09:00:00Z"));
    expect(overrun(ahead, earlyDay)).toEqual(["go.errors.3"]);
  });
});

describe("a trial whose releases were not counted", () => {
  const why = "the clone is cut short: run git fetch --unshallow --tags";
  const { rows } = governed({ trial_releases: 1 });
  const unread = [{ what: "rule-trials", why }];
  const overrun = (of: typeof rows): AttentionGroup | undefined =>
    attentionView(of, earlyDay).groups.find((g) => g.kind === "trial-overrun");

  it("is no item and no zero: the rules on trial are held with the reason", () => {
    const group = overrun({ ...rows, "not-checked": unread });
    expect(group?.items).toEqual([]);
    expect(group?.uncounted).toEqual({
      rules: ["base.errors.2", "go.errors.3"],
      why,
    });
  });

  it("is a true count where no row says otherwise, none included", () => {
    const other = [{ what: "proof-age", why }];
    expect(overrun({ ...rows, "not-checked": other })?.uncounted).toBeNull();
    const none = overrun({ ...rows, "rule-trials": [] });
    expect(none?.items).toEqual([]);
    expect(none?.uncounted).toBeNull();
  });
});

describe("high override rate", () => {
  it("is never computed: the page carries no batches, and the group says so", () => {
    const group = early.groups.find((g) => g.kind === "override-rate");
    expect(group?.items).toEqual([]);
    expect(group?.needsBatches).toBe(true);
  });
});

describe("the further list", () => {
  it("holds one item a conflict, with every rule in it", () => {
    const rows = page.rows;
    const [first] = rows.conflicts;
    if (first === undefined) throw new Error("the fixture has no conflict");
    const two = [first, { ...first, id: "go.errors.2" }];
    const view = attentionView({ ...rows, conflicts: two }, earlyDay);
    expect(view.conflicts).toHaveLength(1);
    expect(view.conflicts[0]).toMatchObject({
      n: 1,
      rules: ["go.errors.1", "go.errors.2"],
    });
  });

  it("is empty where no row is, as in a project and in a release", () => {
    const rows = { ...page.rows, conflicts: [] };
    expect(attentionView(rows, earlyDay).conflicts).toEqual([]);
  });
});

describe("the filter", () => {
  it("leaves one group, and the counts stay the book's", () => {
    const view = viewOf(page, earlyDay, { kind: "blocked" });
    expect(view.shownGroups.map((g) => g.kind)).toEqual(["blocked"]);
    expect(view.itemCount).toBe(early.itemCount);
  });
});

describe("a book where every rule is proposed", () => {
  it("says so, so the whole book is read at once", () => {
    const proposed = keepRules(page, (id) => id === "go.errors.2");
    expect(viewOf(proposed, earlyDay).allProposed).toBe(true);
    expect(early.allProposed).toBe(false);
  });
});

describe("no page of its own", () => {
  it("is in no rendering of the fixture's manifest: attention is computed on demand and would be stale tomorrow", () => {
    // A manifest is not among the page's rows: it is read from the contract's
    // fixture.
    const { renderings } = z
      .object({ renderings: z.array(z.object({ path: z.string() })).min(1) })
      .parse(JSON.parse(manifestText));
    expect(
      renderings.map((r) => r.path).filter((p) => p.includes("attention")),
    ).toEqual([]);
  });
});
