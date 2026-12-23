// The atlas walked in a browser (conformance/atlas.json): each view, in each
// packaging that reaches it, with its "shows" and "cannot" lines as assertions,
// one named case a line. A line that waits is skipped under the reason it gives,
// and a line with no case fails. A packaging's own test says how its page is
// loaded (Host) and calls walk(). Each case opens its view by its own address,
// so it runs alone under -t.
import { afterEach, describe, expect, test, vi } from "vitest";
import * as z from "zod";
import atlasText from "../../../conformance/atlas.json?raw";
import reportText from "../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import { addresses, type View } from "./addresses.ts";
import type { RowsDocumentValue } from "../data/index.ts";
import { fixtureDocuments, keepRules, rowsOf } from "./rows.ts";

// What this walk reads of the atlas; test/atlas.test.ts holds its whole shape.
const lineSchema = z.looseObject({
  id: z.string(),
  waits: z.string().optional(),
});
const linesSchema = z.looseObject({
  shows: z.array(lineSchema),
  cannot: z.array(lineSchema),
});
const atlas = z
  .looseObject({
    readyOnly: z.array(z.string()),
    every: linesSchema,
    views: z.array(
      linesSchema.extend({
        view: z.string(),
        packagings: z.array(z.string()),
      }),
    ),
  })
  .parse(JSON.parse(atlasText));

const standings = [
  "enforced",
  "reviewed",
  "planned",
  "advisory",
  "proposed",
  "retired",
];

type Rows = RowsDocumentValue;

// The document sets a case can ask for, by name: the fixture, and the fixture
// with one thing changed.
const sets = {
  fixture: (p: Rows): Rows => p,
  unreleased: (p: Rows): Rows => ({ ...p, released: false }),
  "no-rules": (p: Rows): Rows => ({
    ...p,
    documents: {
      ...p.documents,
      proof: [],
      health: p.documents.health.map((n) => ({
        name: n.name,
        value: null,
        reason: "no rules",
      })),
    },
    rows: {
      ...keepRules(p, () => false).rows,
      bindings: [],
      "rules-held": [],
      "coverage-entries": [],
      "rule-history": [],
    },
  }),
  "no-proof": (p: Rows): Rows => ({
    ...p,
    documents: {
      ...p.documents,
      health: p.documents.health.map((n) =>
        n.name === "proof-pass-rate"
          ? { name: n.name, value: null, reason: "no proof ran" }
          : n,
      ),
    },
  }),
  // The stylelint preset "base" adopted whole: one rung-0 binding under its
  // name, however many entries the preset holds.
  preset: (p: Rows): Rows => {
    const [first] = p.rows.bindings;
    if (first === undefined) throw new Error("the fixture holds bindings");
    const its = (x: { id: string; tool: string }): boolean =>
      x.id === first.id && x.tool === first.tool;
    const bound = p.rows["rule-bindings"].find(
      (x) => its(x) && x.key === first.entry,
    );
    if (bound === undefined) throw new Error("the fixture binds its rule");
    const other = <T extends { tool: string }>(x: T): boolean =>
      x.tool !== "stylelint";
    const entry = { id: first.id, tool: "stylelint", entry: "base" };
    return {
      ...p,
      rows: {
        ...p.rows,
        bindings: [...p.rows.bindings.filter(other), entry],
        "coverage-entries": [
          ...p.rows["coverage-entries"].filter(other),
          { ...entry, traced: true },
        ],
        "rule-bindings": [
          ...p.rows["rule-bindings"].filter(other),
          { ...bound, tool: "stylelint", key: "base", rung: 0 },
        ],
        "rule-tools": [
          ...p.rows["rule-tools"].filter(other),
          {
            id: first.id,
            tool: "stylelint",
            rung: 0,
            fix: bound.remedy !== "",
          },
        ],
      },
    };
  },
};
type SetName = keyof typeof sets;

export interface Given {
  readonly address?: string;
  readonly set?: SetName;
  /** The report beside the page, which only the standalone page reads. */
  readonly report?: string | null;
  /** The address in the page's own address bar, for a case that reads it. */
  readonly paged?: boolean;
}

export interface Loaded extends Given {
  readonly address: string;
  readonly set: SetName;
  /** The documents the set's page reads: rows.json. */
  readonly documents: readonly { file: string; text: string }[];
}

export interface Page {
  readonly main: string;
  /** Where the explorer drew itself: the document, or its shadow root. */
  readonly root: Document | ShadowRoot;
  /** Everything the explorer says. */
  readonly text: () => string;
  readonly address: () => string;
  /** What the page asked for that is not its own files. */
  readonly strayed: () => string[];
}

export interface Host {
  readonly name:
    "standalone" | "iframe" | "element" | "plugin-docs" | "plugin-portal";
  /** What the here view's address gets instead, in a packaging without it. */
  readonly refuses: { readonly selector: string; readonly says: string };
  readonly load: (given: Loaded) => Promise<Page>;
  /** Takes the last page down; safe to call with none. */
  readonly close: () => void;
}

function load(host: Host, given: Given): Promise<Page> {
  const set = given.set ?? "fixture";
  return host.load({
    ...given,
    address: given.address ?? "#/rules",
    set,
    documents: fixtureDocuments(sets[set](rowsOf())),
  });
}

/** The page at an address, once its view has read its data. */
async function open(host: Host, view: View, given: Given = {}): Promise<Page> {
  const page = await load(host, {
    address: addresses[view],
    ...given,
  });
  const drawn =
    view === "rules" ? '[data-part="rules-view"]' : `[data-view="${view}"]`;
  await expect
    .poll(() => page.root.querySelector(drawn)?.getAttribute("data-state"), {
      timeout: 10_000,
    })
    // A view with no rule to draw, or a page with no report, says it is empty.
    .toMatch(/^(ready|empty)$/);
  return page;
}

const all = (page: Page, selector: string): Element[] => [
  ...page.root.querySelectorAll(selector),
];
const textOf = (page: Page, selector = page.main): string =>
  all(page, selector)
    .map((e) => e.textContent)
    .join(" ");
const part = (page: Page, name: string): string =>
  textOf(page, `[data-part="${name}"]`);

/** The table row, or list item, that begins with this id. */
function row(page: Page, id: string): Element {
  const found = all(page, "tr, li").find((e) =>
    e.textContent.trimStart().startsWith(id),
  );
  if (found === undefined) throw new Error(`no row ${id}`);
  return found;
}

function press(page: Page, selector: string, label: string): void {
  const found = [...page.root.querySelectorAll<HTMLElement>(selector)].find(
    (e) => e.textContent.trim() === label,
  );
  if (found === undefined) throw new Error(`no control ${label}`);
  found.click();
}

/** Types into a controlled input of any packaging's page. */
function type(page: Page, selector: string, value: string): void {
  const input = page.root.querySelector<HTMLInputElement>(selector);
  const win = input?.ownerDocument.defaultView ?? null;
  if (input === null || win === null) throw new Error(`no input ${selector}`);
  Object.getOwnPropertyDescriptor(
    win.HTMLInputElement.prototype,
    "value",
  )?.set?.call(input, value);
  input.dispatchEvent(new win.Event("input", { bubbles: true }));
}

const standingOf = (e: Element): string =>
  e.getAttribute("data-standing") ?? "";

const paintedStandings = (page: Page): string[] => [
  ...new Set(all(page, "[data-standing]").map(standingOf)),
];

// The parts of the fixture report a case changes; the rest is kept as it is.
const reportSchema = z.looseObject({
  release: z.looseObject({ version: z.string() }),
  sections: z.array(
    z.looseObject({
      per_rule: z.array(z.looseObject({ rule: z.string() })),
    }),
  ),
});

/** The fixture report as another release's, with a rule the page has not. */
function otherRelease(added: boolean): string {
  const report = reportSchema.parse(JSON.parse(reportText));
  report.release.version = "9.9.9";
  if (added) {
    report.sections[0]?.per_rule.push({
      rule: "zz.new.1",
      standing: "planned",
      observation: "not observed",
    });
  }
  return JSON.stringify(report);
}

const tile = (page: Page, label: string): Element | undefined =>
  all(page, '[data-part="health-tile"]').find((t) =>
    t.textContent.startsWith(label),
  );

const kindOf = (e: Element): string | null => e.getAttribute("data-kind");

const found = (page: Page, selector: string) => (): Element | null =>
  page.root.querySelector(selector);

/** The elements that paint one of the standings, not another state. */
const painted = (page: Page): Element[] =>
  all(page, "[data-standing]").filter((e) => standings.includes(standingOf(e)));

/** The fixture report with go.errors.1 dropped by an overlay. */
function excluded(): string {
  const report = reportSchema.parse(JSON.parse(reportText));
  const rule = report.sections[0]?.per_rule.find(
    (r) => r.rule === "go.errors.1",
  );
  Object.assign(rule ?? {}, { observation: "excluded" });
  return JSON.stringify(report);
}

const colourOf = (e: Element | null): string =>
  e === null ? "" : getComputedStyle(e).color;

type Case = (host: Host) => Promise<void>;

// One case a line of a view, by the line's id.
const cases: Readonly<Record<string, Case>> = {
  "rules/filters": async (p) => {
    const page = await open(p, "rules", {
      address: "#/rules?standing=enforced",
    });
    expect(textOf(page)).toContain("2 of 15 rules match");
    expect(row(page, "go.errors.1")).toBeDefined();
    expect(textOf(page)).not.toContain("base.naming.1");
  },
  "rules/live-counts": async (p) => {
    const page = await open(p, "rules");
    expect(textOf(page)).toContain("15 of 15 rules match");
    type(page, 'input[type="search"]', "go.errors");
    await expect.poll(() => textOf(page)).toContain("3 of 15 rules match");
  },
  "rules/marks": async (p) => {
    const page = await open(p, "rules");
    const found = row(page, "base.errors.1");
    expect(found.querySelector('[data-standing="planned"]')).not.toBeNull();
    expect(found.querySelector('[data-mark="unproven"]')).not.toBeNull();
  },
  "rules/no-rules": async (p) => {
    const page = await open(p, "rules", { set: "no-rules" });
    expect(textOf(page)).toContain("no rules");
    expect(textOf(page)).toContain("read the handbook");
    expect(textOf(page)).not.toContain("No rules match");
  },
  "rules/seventh-standing": async (p) => {
    const page = await open(p, "rules");
    expect(standings).toEqual(expect.arrayContaining(paintedStandings(page)));
  },
  "rule/anatomy": async (p) => {
    const page = await open(p, "rule");
    expect(part(page, "rule-statement")).toContain("Wrap an error");
    expect(textOf(page)).toContain("Reasoning");
    expect(part(page, "rule-decision")).toContain("wrap-errors");
    expect(part(page, "rule-source")).toContain("Effective Go");
  },
  "rule/bindings": async (p) => {
    const page = await open(p, "rule");
    expect(part(page, "rule-binding")).toContain("golangci-lint/wrapcheck");
    expect(part(page, "rule-binding")).toContain("golangci-lint/errorlint");
  },
  "rule/proof-grid": async (p) => {
    const page = await open(p, "rule");
    for (const binding of all(page, '[data-part="rule-binding"]')) {
      expect(binding.textContent).toMatch(/Proof.*pass/);
    }
  },
  "rule/history": async (p) => {
    const page = await open(p, "rule");
    expect(part(page, "rule-history")).toContain("promote");
    expect(part(page, "rule-history")).toContain("alex");
  },
  "rule/relations": async (p) => {
    const page = await open(p, "rule");
    expect(textOf(page)).toContain("see-also go.layout");
  },
  "rule/review-question": async (p) => {
    const page = await open(p, "rule", { address: "#/rules/go.layout.1" });
    expect(part(page, "rule-binding")).toContain("review/layout-reviewed");
  },
  "rule/marks": async (p) => {
    const page = await open(p, "rule");
    const head = page.root.querySelector('[data-part="rule-standing"]');
    expect(head?.querySelector('[data-standing="enforced"]')).not.toBeNull();
    expect(head?.querySelector('[data-mark="blocked"]')).not.toBeNull();
  },
  "rule/review-pass-fail": async (p) => {
    const page = await open(p, "rule", { address: "#/rules/go.layout.1" });
    expect(part(page, "rule-binding")).toContain("Proof—none");
  },
  "relations/any-entity": async (p) => {
    const entities = {
      rule: "go.errors.1",
      decision: "wrap-errors",
      source: "effective-go",
      binding: "go.errors.1/golangci-lint/wrapcheck",
      "tool-entry": "golangci-lint",
      part: "go",
      term: "wrap",
    };
    const unanswered: string[] = [];
    for (const [kind, id] of Object.entries(entities)) {
      const page = await open(p, "relations", {
        address: `#/relations/${kind}/${encodeURIComponent(id)}`,
      });
      const said = textOf(page);
      if (
        !said.includes(`Around ${kind.replace("-", " ")} ${id}`) ||
        !/[1-9]\d* connections? shown/.test(said)
      ) {
        unanswered.push(kind);
      }
      p.close();
    }
    expect(unanswered).toEqual([]);
  },
  "rulebooks/chain": async (p) => {
    const page = await open(p, "rulebooks");
    expect(part(page, "rulebooks-chain")).toContain("fixture-parent");
    expect(part(page, "rulebooks-chain")).toContain("fixture-base");
  },
  "rulebooks/imports": async (p) => {
    const page = await open(p, "rulebooks");
    expect(part(page, "rulebooks-imports")).toContain("fixture-other");
  },
  "rulebooks/rule-maps": async (p) => {
    const page = await open(p, "rulebooks");
    expect(textOf(page)).toContain("1 kept, 1 tighter, 1 weaker, 1 gone");
  },
  "tools/tools": async (p) => {
    const page = await open(p, "tools");
    for (const tool of ["golangci-lint", "stylelint", "sqlfluff"]) {
      expect(row(page, tool)).toBeDefined();
    }
  },
  "coverage/no-rules": async (p) => {
    const page = await open(p, "coverage", { set: "no-rules" });
    expect(textOf(page)).toContain("no rules");
  },
  "coverage/preset-entry-by-entry": async (p) => {
    const page = await open(p, "coverage", { set: "preset" });
    expect(textOf(page)).toContain("stylelint: traced 1 of 1");
  },
  "standing/bars": async (p) => {
    const page = await open(p, "standing");
    expect(paintedStandings(page).sort()).toEqual([...standings].sort());
  },
  "standing/seventh-standing": async (p) => {
    const page = await open(p, "standing");
    expect(standings).toEqual(expect.arrayContaining(paintedStandings(page)));
    expect(all(page, '[data-mark="trial"]')).not.toEqual([]);
  },
  "health/seven": async (p) => {
    const page = await open(p, "health");
    const own = page.root.querySelector('[data-part="health-set"]');
    expect(own?.querySelectorAll('[data-part="health-tile"]')).toHaveLength(7);
  },
  "health/value-or-reason": async (p) => {
    const page = await open(p, "health", { set: "no-proof" });
    for (const tile of all(page, '[data-part="health-tile"]')) {
      expect(tile.textContent).toMatch(/\d|—/);
    }
    expect(textOf(page)).toContain("no proof ran");
  },
  "health/no-rules": async (p) => {
    const page = await open(p, "health", { set: "no-rules" });
    expect(textOf(page)).toContain("no rules");
  },
  "health/zero-for-missing": async (p) => {
    const page = await open(p, "health", { set: "no-proof" });
    const missing = tile(page, "Proof pass rate");
    expect(missing?.querySelector('[data-part="dash"]')).not.toBeNull();
    expect(missing?.textContent).not.toContain("%");
  },
  "health/names-a-project": async (p) => {
    // Only a report names a project: the page beside one says what it says
    // without one.
    const beside = textOf(await open(p, "health"));
    p.close();
    expect(textOf(await open(p, "health", { report: null }))).toBe(beside);
  },
  "changelog/per-release": async (p) => {
    const page = await open(p, "changelog");
    expect(all(page, '[data-part="changelog-release"]')).toHaveLength(3);
    expect(part(page, "changelog-change")).toContain("go.errors.3");
  },
  "changelog/consumer-action": async (p) => {
    const page = await open(p, "changelog");
    const changes = all(page, '[data-part="changelog-change"]');
    expect(changes).toHaveLength(8);
    for (const change of changes) {
      expect(change.textContent).toContain("Consumer action");
    }
  },
  "changelog/remedy": async (p) => {
    const page = await open(p, "changelog");
    for (const change of all(page, '[data-part="changelog-change"]')) {
      expect(change.textContent).toContain("Remedy");
    }
    expect(textOf(page)).toContain("Remedy");
  },
  "terms/definition": async (p) => {
    const page = await open(p, "terms");
    expect(part(page, "terms-definition")).toContain(
      "A check that stops a push when it fails.",
    );
  },
  "terms/literal": async (p) => {
    const page = await open(p, "terms");
    expect(textOf(page)).toContain("make check");
  },
  "attention/kinds": async (p) => {
    const page = await open(p, "attention");
    // Seven kinds with a group each, and the open conflicts.
    const kinds = all(
      page,
      '[data-part="attention-group"], [data-kind="conflicts"]',
    );
    expect(new Set(kinds.map(kindOf)).size).toBe(8);
    for (const item of all(page, '[data-part="attention-item"]')) {
      expect(item.textContent).toContain("Why");
    }
  },
  "attention/override-rate": async (p) => {
    const page = await open(p, "attention");
    expect(
      all(
        page,
        '[data-kind="override-rate"] [data-part="attention-item"], [data-part="attention-item"][data-kind="override-rate"]',
      ),
    ).toEqual([]);
  },
  "here/no-report": async (p) => {
    const page = await open(p, "here", { report: null });
    expect(part(page, "here-empty")).toContain("run report");
    expect(page.root.querySelector('[data-part="here-open"]')).not.toBeNull();
  },
  "here/other-release-banner": async (p) => {
    const page = await open(p, "here", { report: otherRelease(false) });
    expect(textOf(page)).toContain("9.9.9");
  },
  "here/other-release-rows": async (p) => {
    const page = await open(p, "here", { report: otherRelease(true) });
    const marked = '[data-part="here-other-release"]';
    expect(row(page, "zz.new.1").querySelector(marked)).not.toBeNull();
    expect(row(page, "go.errors.1").querySelector(marked)).toBeNull();
  },
  "here/excluded": async (p) => {
    const page = await open(p, "here", { report: excluded() });
    const dropped = row(page, "go.errors.1");
    expect(dropped.textContent).toContain("excluded");
    expect(dropped.textContent).toContain("decision wrap-errors");
    const muted = colourOf(dropped.querySelector(".gr-here-from"));
    expect(colourOf(dropped)).toBe(muted);
    expect(colourOf(dropped.querySelector('[data-part="status-mark"]'))).toBe(
      muted,
    );
  },
  "here/outside-standalone": async (p) => {
    const page = await load(p, { address: "#/here" });
    await expect.poll(found(page, p.refuses.selector)).not.toBeNull();
    expect(page.root.querySelector('[data-part="here-open"]')).toBeNull();
  },
};

// The lines every view holds, each a case for each view it is seen in. Which
// views: those that draw a standing, and those with a filter, by the control
// that sets it.
const filtered: Partial<Record<View, (page: Page) => [string, () => void]>> = {
  rules: (page) => [
    "q=go",
    () => {
      type(page, 'input[type="search"]', "go");
    },
  ],
  tools: (page) => [
    "tool=sqlfluff",
    () => {
      press(page, "button", "sqlfluff");
    },
  ],
  standing: (page) => [
    "base",
    () => {
      press(page, "button", "base");
    },
  ],
  changelog: (page) => [
    "change=added",
    () => {
      press(page, "a", "added");
    },
  ],
  attention: (page) => [
    "kind=unproven",
    () => {
      press(page, "a", "Unproven binding");
    },
  ],
};
const paints: readonly View[] = [
  "rules",
  "rule",
  "tools",
  "coverage",
  "standing",
  "here",
];

type ViewCase = (host: Host, view: View) => Promise<void>;

const every: Readonly<
  Record<string, { in: (p: Host, v: View) => boolean; run: ViewCase }>
> = {
  "standing-in-words": {
    in: (_, v) => paints.includes(v),
    run: async (p, v) => {
      const page = await open(p, v);
      const marks = painted(page);
      expect(marks).not.toEqual([]);
      for (const mark of marks) {
        const word = standingOf(mark);
        // A mark carries its word; a bar's segment is written beside the bar.
        expect(
          mark.matches('[data-part="status-mark"]')
            ? mark.textContent
            : textOf(page),
        ).toContain(word);
      }
    },
  },
  "filters-in-address": {
    in: (_, v) => filtered[v] !== undefined,
    run: async (p, v) => {
      const page = await open(p, v, { paged: true });
      const control = filtered[v];
      if (control === undefined) throw new Error(`no control for ${v}`);
      const [held, set] = control(page);
      expect(page.address()).not.toContain(held);
      set();
      await expect.poll(page.address).toContain(held);
    },
  },
  "unreleased-mark": {
    in: () => true,
    run: async (p, v) => {
      const page = await open(p, v, { set: "unreleased" });
      expect(page.text()).toContain(
        "Unreleased rulebook: not a published release.",
      );
    },
  },
  "says-packaging": {
    in: (p, v) => p.name !== "standalone" && v === "rules",
    run: async (p) => {
      const page = await load(p, { address: "#/here" });
      await expect.poll(page.text).toContain(p.refuses.says);
    },
  },
  "computes-nothing-else": {
    in: () => true,
    run: async (p, v) => {
      const page = await open(p, v);
      expect(page.strayed()).toEqual([]);
    },
  },
};

type Line = z.output<typeof lineSchema>;

const lines = (v: { shows: Line[]; cannot: Line[] }): Line[] => [
  ...v.shows,
  ...v.cannot,
];

const isView = (name: string): name is View => Object.hasOwn(addresses, name);

const views: readonly View[] = Object.keys(addresses).filter(isView);

const rows = atlas.views.map((v) => {
  const { view } = v;
  if (!isView(view)) throw new Error(`no view ${view}`);
  return { ...v, view };
});

/** The atlas walked in one packaging, under the name the atlas lists it by. */
export function walk(host: Host): void {
  afterEach(() => {
    host.close();
    vi.restoreAllMocks();
  });

  describe(`${host.name}`, () => {
    test("a case is a line of the atlas, and the atlas's views are the app's", () => {
      const written = rows.flatMap((v) =>
        lines(v).map((l) => `${v.view}/${l.id}`),
      );
      expect(Object.keys(cases).filter((c) => !written.includes(c))).toEqual(
        [],
      );
      expect(Object.keys(every).sort()).toEqual(
        lines(atlas.every)
          .map((l) => l.id)
          .sort(),
      );
      expect(rows.map((v) => v.view).sort()).toEqual([...views].sort());
    });

    for (const view of rows) {
      const reached = view.packagings.includes(host.name);
      for (const line of lines(view)) {
        const id = `${view.view}/${line.id}`;
        // A view the packaging does not reach holds only the line that says so.
        if (reached === (line.id === "outside-standalone")) continue;
        if (line.waits !== undefined) {
          test.todo(`${id} waits: ${line.waits}`);
          continue;
        }
        test(`${view.view}/${line.id}`, async () => {
          const run = cases[id];
          if (run === undefined) throw new Error(`no case for ${id}`);
          await expect(run(host)).resolves.toBeUndefined();
        });
      }
      // A ready-only packaging is a mount of the element, which walks the rest.
      if (!reached || atlas.readyOnly.includes(host.name)) continue;
      for (const line of lines(atlas.every)) {
        const held = every[line.id];
        if (held === undefined || !held.in(host, view.view)) continue;
        test(`${view.view} every/${line.id}`, async () => {
          await expect(held.run(host, view.view)).resolves.toBeUndefined();
        });
      }
    }
  });
}
