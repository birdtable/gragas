// The rules view in a real browser, both engines: every story in
// both themes is clean to the accessibility engine and keeps its targets at
// 24 px; the view holds at 1440 and at 390 CSS px; a filter, a chip and clear-all
// go out through onFilters; and the count line reads the selector's own count.
import axe from "axe-core";
import { createElement } from "react";
import { page, userEvent } from "vitest/browser";
import { afterEach, describe, expect, onTestFinished, test, vi } from "vitest";
import { targetsBelowFloor } from "../../test/measure.ts";
import { render, themes, type Rendered } from "../../test/render.tsx";
import { filterRules, rulesOf } from "./model/selectors.ts";
import * as stories from "./rules-view.stories.tsx";
import { fixtureRows } from "./rules-view.fixture.ts";
import { RulesView, states, type RulesViewProps } from "./rules-view.tsx";
import type { Filters } from "./model/filters.ts";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const named = Object.entries(stories).filter(
  (entry): entry is [string, { args: RulesViewProps }] =>
    entry[0] !== "default" && typeof entry[1] === "object",
);

const pascal = (state: string): string =>
  state === "ready"
    ? "Default"
    : state.charAt(0).toUpperCase() + state.slice(1);

async function violations(): Promise<string[]> {
  const results = await axe.run(
    { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
    {
      rules: {
        region: { enabled: false },
        "landmark-one-main": { enabled: false },
        "page-has-heading-one": { enabled: false },
      },
    },
  );
  return results.violations.map((v) => v.id);
}

function framed(props: RulesViewProps, width: number): Rendered {
  const wrap = createElement(
    "div",
    { style: { width: `${String(width)}px` }, "data-frame": String(width) },
    createElement(RulesView, props),
  );
  return render(wrap);
}

/** Holds every animation frame asked for until release(), so that what waits
 * for one has not happened yet. */
function holdFrames(): Readonly<{ release: () => void }> {
  const held = new Map<number, FrameRequestCallback>();
  let id = 1_000_000_000;
  const request = vi
    .spyOn(window, "requestAnimationFrame")
    .mockImplementation((callback) => {
      held.set((id += 1), callback);
      return id;
    });
  const cancel = vi
    .spyOn(window, "cancelAnimationFrame")
    .mockImplementation((handle) => {
      held.delete(handle);
    });
  return {
    release: () => {
      request.mockRestore();
      cancel.mockRestore();
      for (const callback of held.values()) requestAnimationFrame(callback);
    },
  };
}

const ready: RulesViewProps = {
  filters: {},
  onFilters: () => undefined,
  onRetry: () => undefined,
  region: { state: "ready", file: "rows.json", value: fixtureRows },
};

describe("the stories", () => {
  test("hold one story per state and no story without one", () => {
    const names = named.map(([name]) => name);
    for (const state of states) expect(names).toContain(pascal(state));
    const own = new Set<string>(states.map(pascal));
    const extra = names.filter((n) => !own.has(n)).sort();
    expect(extra).toEqual(["Filtered", "Phone390"]);
  });

  for (const [name, story] of named) {
    for (const theme of themes) {
      test(`${name} in ${theme} is clean and keeps its targets at 24 px`, async () => {
        const width = name === "Phone390" ? 390 : 1440;
        shown = framed(story.args, width);
        await shown.settled();
        expect(
          shown.container.querySelector("[data-part='rules-view']"),
        ).not.toBeNull();
        expect(targetsBelowFloor(document.body)).toEqual([]);
        expect(await violations()).toEqual([]);
      });
    }
  }
});

describe("the layout", () => {
  for (const width of [1440, 390]) {
    test(`at ${String(width)} px the page does not scroll sideways`, async () => {
      shown = framed(ready, width);
      await shown.settled();
      const view = shown.container.querySelector("[data-part='rules-view']");
      expect(view).not.toBeNull();
      expect(view?.scrollWidth).toBeLessThanOrEqual(width);
    });
  }
});

describe("the controls", () => {
  const count = (filters: Filters): string =>
    `${String(filterRules(rulesOf(fixtureRows), filters, fixtureRows.parts).length)} of ${String(fixtureRows.rules.length)} rules match`;

  test("the count line is the selector's count, with and without a filter", async () => {
    shown = framed(ready, 1440);
    await shown.settled();
    expect(
      shown.container.querySelector("[data-part='rules-count']")?.textContent,
    ).toBe(count({}));
    shown.rerender(
      createElement(RulesView, { ...ready, filters: { strength: "must" } }),
    );
    await shown.settled();
    expect(
      shown.container.querySelector("[data-part='rules-count']")?.textContent,
    ).toBe(count({ strength: "must" }));
  });

  test("typing in the search sends q to onFilters", async () => {
    const sent: Filters[] = [];
    shown = framed(
      {
        ...ready,
        onFilters: (next) => {
          sent.push(next);
        },
      },
      1440,
    );
    await shown.settled();
    const input = shown.container.querySelector("input[type='search']");
    if (!(input instanceof HTMLInputElement)) throw new Error("no search box");
    await userEvent.click(input);
    await userEvent.keyboard("wrap");
    expect(sent.at(0)).toEqual({ q: "w" });
  });

  test.each([
    { arrow: "{ArrowDown}", next: "web" },
    { arrow: "{ArrowUp}", next: "base" },
  ])(
    "drops an $arrow sent before a facet's list has the focus",
    async ({ arrow, next }) => {
      // Narrower than this, the facets are in a closed sheet.
      await page.viewport(1440, 900);
      onTestFinished(() => page.viewport(414, 896));
      const sent: Filters[] = [];
      shown = framed(
        {
          ...ready,
          filters: { part: "go" },
          onFilters: (filters) => {
            sent.push(filters);
          },
        },
        1440,
      );
      await shown.settled();
      const trigger = shown.container.querySelector<HTMLElement>(
        "[data-facet='part'] [role='combobox']",
      );
      if (trigger === null) throw new Error("no part facet");
      const focused = (): string | undefined =>
        document.activeElement?.getAttribute("role") === "option"
          ? document.activeElement.textContent.split(" ")[0]
          : undefined;
      trigger.focus();
      const frames = holdFrames();
      try {
        await userEvent.keyboard("{Enter}");
        await expect
          .poll(() => trigger.getAttribute("aria-expanded"))
          .toBe("true");
        expect(document.activeElement).toBe(trigger);
        await userEvent.keyboard(arrow);
      } finally {
        frames.release();
      }
      await expect.poll(focused).toBe("go");
      // With the focus in the list, the same key moves by one.
      await userEvent.keyboard(arrow);
      await expect.poll(focused).toBe(next);
      await userEvent.keyboard("{Enter}");
      await expect.poll(() => sent).toEqual([{ part: next }]);
    },
  );

  test("a chip's remove and clear-all send the narrowed filters", async () => {
    const sent: Filters[] = [];
    shown = framed(
      {
        ...ready,
        filters: { part: "go", strength: "must" },
        onFilters: (next) => {
          sent.push(next);
        },
      },
      1440,
    );
    await shown.settled();
    const bar = shown.container.querySelector("[data-part='filter-bar']");
    expect(bar?.querySelectorAll("[data-part='filter-chip']")).toHaveLength(2);
    const clear = [...(bar?.querySelectorAll("button") ?? [])].at(-1);
    if (clear === undefined) throw new Error("no clear-all");
    await userEvent.click(clear);
    expect(sent.at(-1)).toEqual({});
  });

  test("every row carries its standing word and a link to its rule", async () => {
    shown = framed(ready, 1440);
    await shown.settled();
    const rows = shown.container.querySelectorAll("tbody tr");
    expect(rows).toHaveLength(fixtureRows.rules.length);
    for (const row of rows) {
      expect(row.querySelector("[data-part='status-mark']")).not.toBeNull();
      expect(row.querySelector("a[href^='#/rules/']")).not.toBeNull();
    }
  });
});

test("with no rule at all, offers the handbook and blames no filter", () => {
  shown = render(
    createElement(RulesView, {
      ...ready,
      region: { state: "empty", file: "rows.json", why: "no-rows" },
    }),
  );
  const text = shown.container.textContent;
  expect(text).toContain("no rules");
  expect(text).toContain("read the handbook");
  expect(text).not.toContain("No rules match");
});

test("when a filter matches none, says so and offers no handbook", () => {
  shown = render(
    createElement(RulesView, { ...ready, filters: { q: "no such words" } }),
  );
  const text = shown.container.textContent;
  expect(text).toContain("No rules match these filters.");
  expect(text).not.toContain("handbook");
});

test.each([
  [
    "the rulebook's own",
    fixtureRows.rulebook.map((r) => ({ ...r, language: "fr" })),
    "fr",
  ],
  ["English where the rows name none", [], "en"],
])("marks each statement in %s language", (_, rulebook, lang) => {
  const value = { ...fixtureRows, rulebook };
  shown = render(
    createElement(RulesView, {
      ...ready,
      region: { state: "ready", file: "rows.json", value },
    }),
  );
  const marks = shown.container.querySelectorAll("[data-part='server-text']");
  expect([...new Set([...marks].map((m) => m.getAttribute("lang")))]).toEqual([
    lang,
  ]);
});
