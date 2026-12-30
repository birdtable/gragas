// The health view in a real browser, both engines: the same
// component renders with no provider, in both themes, at 1440 and at 390
// pixels' width; every state it declares draws; the seven numbers show with
// their derivation as text and as the title; the dash carries its reason; a
// number the release does not state is never a zero.
import axe from "axe-core";
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { userEvent } from "vitest/browser";
import { measure, targetsBelowFloor } from "../../test/measure.ts";
import { render, themes, type Rendered } from "../../test/render.tsx";
import * as stories from "./coverage.stories.tsx";
import { CoverageRegion, type CoverageRegionProps } from "./coverage.tsx";
import { rowsOf } from "./fixture.ts";
import { keepRules } from "../../test/rows.ts";
import { holdsOf } from "../../test/holds.ts";
import {
  LoadError,
  type HoldsValue,
  type QuerySnapshot,
} from "../../data/index.ts";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const table = {
  Default: stories.Default,
  Empty: stories.Empty,
  Error: stories.Error,
  Loading: stories.Loading,
  Phone390: stories.Phone390,
  Stale: stories.Stale,
};
const names = Object.keys(table);
const args = (name: string): CoverageRegionProps => {
  const found = Object.entries(table).find(([n]) => n === name)?.[1].args;
  if (
    found?.region === undefined ||
    found.onRetry === undefined ||
    found.chosen === undefined
  ) {
    throw new Error(`${name} has no args`);
  }
  return { region: found.region, chosen: found.chosen, onRetry: found.onRetry };
};
const draw = (props: CoverageRegionProps): ReactElement =>
  createElement(CoverageRegion, props);

async function violations(): Promise<string[]> {
  const results = await axe.run(
    { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
    {
      rules: {
        region: { enabled: false },
        "landmark-one-main": { enabled: false },
      },
    },
  );
  return results.violations.map((v) => v.id);
}

describe("the stories", () => {
  test("name each state the view declares and no other", () => {
    expect(names.sort()).toEqual(
      ["Default", "Empty", "Error", "Loading", "Phone390", "Stale"].sort(),
    );
  });

  for (const name of names) {
    for (const theme of themes) {
      test(`${name} in ${theme} is clean and its targets are 24 px`, async () => {
        shown = render(draw(args(name)), { theme });
        await shown.settled();
        expect(shown.container.querySelector("h1")?.textContent).toBe(
          "Coverage",
        );
        expect(await violations()).toEqual([]);
        expect(targetsBelowFloor(document.body)).toEqual([]);
      });
    }
  }
});

describe("the default story", () => {
  test("draws both ratios with their numbers written beside the bars", () => {
    shown = render(draw(args("Default")));
    const ratios = [
      ...shown.container.querySelectorAll('[data-part="coverage-ratio"]'),
    ];
    expect(ratios.map((r) => r.querySelector("p")?.textContent)).toEqual([
      "11 of 13 live rules have an entry",
      "16 of 16 entries trace to a rule",
    ]);
    for (const r of ratios) expect(r.querySelector("meter")).not.toBeNull();
  });

  test("draws a part's two bars, by part and layer, and the tools' bars", () => {
    shown = render(draw(args("Default")));
    const parts = measure(shown.container, "coverage-part");
    expect(parts).toHaveLength(3);
    const base = shown.container.querySelector('[data-part-slug="base"]');
    expect(base?.querySelectorAll("meter")).toHaveLength(2);
    expect(base?.textContent).toContain("Base (Core)");
    expect(
      shown.container.querySelectorAll('[data-part="coverage-tool"]').length,
    ).toBeGreaterThan(5);
  });

  test("expands the upstream set to its rules, by keyboard", async () => {
    shown = render(draw(args("Default")));
    const trigger = shown.container.querySelector<HTMLButtonElement>(
      '[data-part="coverage-upstream"] button',
    );
    expect(trigger?.textContent).toContain("fixture-parent 0.9.0");
    expect(trigger?.getAttribute("aria-expanded")).toBe("false");
    trigger?.focus();
    await userEvent.keyboard("{Enter}");
    await expect
      .poll(() => trigger?.getAttribute("aria-expanded"))
      .toBe("true");
    expect(shown.container.textContent).toContain("web.forms.3");
  });

  test("paints the chosen standing's bars with that standing's role", () => {
    shown = render(draw(args("Phone390")));
    const meters = [...shown.container.querySelectorAll("meter")];
    expect(meters.length).toBeGreaterThan(0);
    expect(new Set(meters.map((m) => m.dataset["role"]))).toEqual(
      new Set(["green"]),
    );
  });

  test("reads the chosen standing with word and symbol, not colour", () => {
    shown = render(draw(args("Phone390")));
    const current = shown.container.querySelector('[aria-current="true"]');
    expect(current?.textContent).toContain("enforced");
    expect(current?.querySelector('[data-part="status-mark"]')).not.toBeNull();
  });

  test("gives a part with nothing to count a dash and its reason, never zero", () => {
    shown = render(
      draw({
        region: {
          state: "ready",
          file: "rows.json",
          value: keepRules(rowsOf(), (id) => !id.startsWith("web.")),
        },
        chosen: null,
        onRetry: () => undefined,
      }),
    );
    const web = shown.container.querySelector('[data-part-slug="web"]');
    expect(web?.querySelectorAll('[data-part="dash"]').length).toBeGreaterThan(
      0,
    );
    expect(web?.textContent).toContain("no live rules or no entries");
  });
});

describe("the other states", () => {
  test("loading says so and draws no bar", () => {
    shown = render(draw(args("Loading")));
    expect(shown.container.querySelector('[role="status"]')).not.toBeNull();
    expect(shown.container.querySelector("meter")).toBeNull();
  });

  test("empty says no rules and offers the handbook", () => {
    shown = render(draw(args("Empty")));
    expect(shown.container.textContent).toContain("no rules");
    expect(shown.container.textContent).toContain("handbook");
  });

  test("error offers Retry", () => {
    let retried = 0;
    shown = render(
      draw({
        ...args("Error"),
        onRetry: () => {
          retried += 1;
        },
      }),
    );
    shown.container.querySelector("button")?.click();
    expect(retried).toBe(1);
  });

  test("stale keeps the bars and says how old they are", () => {
    shown = render(draw(args("Stale")));
    expect(shown.container.querySelectorAll("meter").length).toBeGreaterThan(2);
    expect(shown.container.textContent).toContain("2 min");
  });
});

const loadedHolds = (value: HoldsValue): QuerySnapshot<HoldsValue> => ({
  status: "success",
  data: { value, from: "network" },
  error: null,
  dataUpdatedAt: 0,
  errorUpdatedAt: 0,
});
const failedHolds = (
  kind: "missing" | "disconnected",
): QuerySnapshot<HoldsValue> => ({
  status: "error",
  data: undefined,
  error: new LoadError({ kind, file: "holds.json" }),
  dataUpdatedAt: 0,
  errorUpdatedAt: 0,
});
const project = (): Element | null =>
  shown?.container.querySelector('[data-part="coverage-project"]') ?? null;
const drawHolds = (holds: QuerySnapshot<HoldsValue>): Rendered =>
  render(draw({ ...args("Default"), holds }));

describe("a project's holds.json", () => {
  test("of the page's release shows its four numbers and each open rule with its reason as text", async () => {
    shown = drawHolds(loadedHolds(holdsOf()));
    const items = [...(project()?.querySelectorAll("li") ?? [])].map(
      (li) => li.textContent,
    );
    expect(items).toEqual([
      "held: 7",
      "held by half: 2",
      "for a reader: 1",
      "open: 2",
      "base.errors.1 waits for a place",
      "web.forms.3 <b>no tool</b>",
    ]);
    expect(project()?.querySelector("b")).toBeNull();
    expect(project()?.querySelector("a")?.getAttribute("href")).toBe(
      "#/rules/base.errors.1",
    );
    await shown.settled();
    expect(await violations()).toEqual([]);
    expect(targetsBelowFloor(document.body)).toEqual([]);
  });

  test("of another release says which and shows none of its numbers", () => {
    shown = drawHolds(loadedHolds(holdsOf({ version: "0.0.1" })));
    expect(project()?.textContent).toContain("0.0.1");
    expect(project()?.querySelector("li")).toBeNull();
  });

  test("on a page of working files shows no number, though name and version are its own", () => {
    const data = { ...rowsOf(), released: false };
    shown = render(
      draw({
        ...args("Default"),
        region: { state: "ready", file: "rows.json", value: data },
        holds: loadedHolds(holdsOf()),
      }),
    );
    expect(project()?.textContent).toContain("working files");
    expect(project()?.textContent).toContain(holdsOf().pin.version);
    expect(project()?.querySelector("li")).toBeNull();
  });

  test("of another major of the contract is told with both versions", () => {
    shown = drawHolds({
      ...failedHolds("disconnected"),
      error: new LoadError({
        kind: "not-ready",
        file: "holds.json",
        documentVersion: "4.0",
        readerVersion: "3.3",
      }),
    });
    expect(project()?.textContent).toContain(
      "holds.json is contract 4.0, and this explorer reads 3.3.",
    );
  });

  test("that was not asked for leaves the view as it is without one", () => {
    shown = drawHolds({
      status: "pending",
      data: undefined,
      error: null,
      dataUpdatedAt: 0,
      errorUpdatedAt: 0,
    });
    expect(project()).toBeNull();
    expect(shown.container.querySelector('[role="alert"]')).toBeNull();
  });

  test("that the host said was there and is not is said", () => {
    shown = drawHolds(failedHolds("missing"));
    expect(project()?.textContent).toContain("holds.json could not be read.");
  });

  test("that could not be read is said, with Retry", () => {
    let retried = 0;
    shown = render(
      draw({
        ...args("Default"),
        holds: failedHolds("disconnected"),
        onRetryHolds: () => {
          retried += 1;
        },
      }),
    );
    expect(project()?.textContent).toContain("holds.json could not be read.");
    project()?.querySelector("button")?.click();
    expect(retried).toBe(1);
  });
});

describe("at 390 pixels", () => {
  test("the bars do not overflow the width", async () => {
    const frame = document.createElement("div");
    frame.style.width = "390px";
    document.body.append(frame);
    try {
      shown = render(draw(args("Phone390")));
      frame.append(shown.container);
      await shown.settled();
      for (const box of measure(frame, "coverage-part")) {
        expect(box.width).toBeLessThanOrEqual(390);
      }
      expect(frame.scrollWidth).toBeLessThanOrEqual(390);
    } finally {
      frame.remove();
    }
  });
});
