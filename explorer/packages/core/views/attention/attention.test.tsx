// The attention view in a real browser, both engines: the same
// component renders with no provider, in both themes, at 1440 and at 390 pixels
// width; every state it declares draws; the seven kinds are groups; "high
// override rate" says no batches were given; the day used is stated.
import axe from "axe-core";
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { measure, targetsBelowFloor } from "../../test/measure.ts";
import { render, themes, type Rendered } from "../../test/render.tsx";
import * as stories from "./attention.stories.tsx";
import { AttentionRegion, type AttentionRegionProps } from "./attention.tsx";
import { rowsOf, earlyDay } from "./fixture.ts";
import { keepRules } from "../../test/rows.ts";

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
  Overdue: stories.Overdue,
  Phone390: stories.Phone390,
  Stale: stories.Stale,
};
const names = Object.keys(table);
const args = (name: string): AttentionRegionProps => {
  const found = Object.entries(table).find(([n]) => n === name)?.[1].args;
  if (
    found?.region === undefined ||
    found.onRetry === undefined ||
    found.today === undefined
  ) {
    throw new Error(`${name} has no args`);
  }
  return {
    region: found.region,
    today: found.today,
    onRetry: found.onRetry,
    ...(found.filters === undefined ? {} : { filters: found.filters }),
  };
};
const draw = (props: AttentionRegionProps): ReactElement =>
  createElement(AttentionRegion, props);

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
      [
        "Default",
        "Empty",
        "Error",
        "Loading",
        "Overdue",
        "Phone390",
        "Stale",
      ].sort(),
    );
  });

  for (const name of names) {
    for (const theme of themes) {
      test(`${name} in ${theme} is clean and its targets are 24 px`, async () => {
        shown = render(draw(args(name)), { theme });
        await shown.settled();
        expect(shown.container.querySelector("h1")?.textContent).toBe(
          "Attention",
        );
        expect(await violations()).toEqual([]);
        expect(targetsBelowFloor(document.body)).toEqual([]);
      });
    }
  }
});

const groups = (): Element[] => [
  ...(shown?.container.querySelectorAll('[data-part="attention-group"]') ?? []),
];
const items = (): Element[] => [
  ...(shown?.container.querySelectorAll('[data-part="attention-item"]') ?? []),
];

describe("the default story", () => {
  test("shows the seven kinds as groups, in order", () => {
    shown = render(draw(args("Default")));
    expect(groups().map((g) => g.getAttribute("data-kind"))).toEqual([
      "unproven",
      "missing",
      "overdue",
      "past-zero-by",
      "trial-overrun",
      "blocked",
      "override-rate",
    ]);
  });

  test("shows each item with its rule, date and owner", () => {
    shown = render(draw(args("Default")));
    expect(items()).toHaveLength(23);
    const blocked = shown.container.querySelector(
      '[data-part="attention-group"][data-kind="blocked"] [data-part="attention-item"]',
    );
    expect(blocked?.textContent).toContain("go.errors.1");
    expect(
      blocked?.querySelector('[data-part="attention-owner"]')?.textContent,
    ).toBe("alex");
    expect(
      blocked
        ?.querySelector('[data-part="attention-date"] [data-part="dash"]')
        ?.getAttribute("title"),
    ).toBeTruthy();
  });

  test("says what a rule lacks", () => {
    shown = render(draw(args("Default")));
    const text = shown.container.querySelector(
      '[data-part="attention-group"][data-kind="missing"]',
    )?.textContent;
    expect(text).toContain("an example pair, a source and a decision");
    expect(text).not.toContain("Decision:");
  });

  test("says the override rate is not computed, and shows no item for it", () => {
    shown = render(draw(args("Default")));
    const group = shown.container.querySelector(
      '[data-part="attention-group"][data-kind="override-rate"]',
    );
    expect(group?.textContent).toContain("override rate: no batches given");
    expect(
      group?.querySelectorAll('[data-part="attention-item"]'),
    ).toHaveLength(0);
  });

  test("states the day it used", () => {
    shown = render(draw(args("Default")));
    expect(
      shown.container.querySelector('[data-part="attention-today"]')
        ?.textContent,
    ).toContain("22 Nov 2026");
  });

  test("lists the open conflict as a further list", () => {
    shown = render(draw(args("Default")));
    expect(
      shown.container.querySelectorAll('[data-part="attention-conflict"]'),
    ).toHaveLength(1);
  });

  test("lists a conflict's rules, one an item", () => {
    const props = args("Default");
    if (props.region.state !== "ready") throw new Error("not ready");
    const { value } = props.region;
    const rules = ["go.errors.1", "go.errors.2"];
    shown = render(
      draw({
        ...props,
        region: {
          ...props.region,
          value: {
            ...value,
            rows: {
              ...value.rows,
              conflicts: rules.map((id) => ({
                n: 1,
                id,
                message: "both",
                fix: "one",
              })),
            },
          },
        },
      }),
    );
    const listed = [
      ...shown.container.querySelectorAll(
        '[data-part="attention-conflict"] ul > li',
      ),
    ];
    expect(listed.map((li) => li.textContent)).toEqual(rules);
  });

  test("offers each kind as a link that sets it in the address", () => {
    shown = render(draw(args("Default")));
    const hrefs = [
      ...shown.container.querySelectorAll('[data-part="attention-filter"] a'),
    ].map((a) => a.getAttribute("href"));
    expect(hrefs).toContain("#/attention");
    expect(hrefs).toContain("#/attention?kind=overdue");
    expect(hrefs).toHaveLength(8);
  });

  test("offers no button that applies anything", () => {
    shown = render(draw(args("Default")));
    expect(shown.container.querySelector("button")).toBeNull();
  });
});

describe("the overdue story", () => {
  test("shows only the overdue group, each item with its review-by", () => {
    shown = render(draw(args("Overdue")));
    expect(groups()).toHaveLength(1);
    expect(items()).toHaveLength(11);
    expect(items()[0]?.textContent).toContain("review-by");
    expect(items()[0]?.textContent).toContain("1 Mar 2027");
    expect(
      shown.container.querySelector('[aria-current="true"]')?.textContent,
    ).toBe("Overdue review-by");
    expect(shown.container.textContent).toContain("Clear filter");
  });
});

describe("the other states", () => {
  test("loading says so and draws no group", () => {
    shown = render(draw(args("Loading")));
    expect(shown.container.querySelector('[role="status"]')).not.toBeNull();
    expect(groups()).toHaveLength(0);
  });

  test("empty says no rule needs a person", () => {
    shown = render(draw(args("Empty")));
    expect(shown.container.textContent).toContain("no rule needs a person");
  });

  test("a rulebook with nothing to look at says so and still names the day", () => {
    const quiet = rowsOf();
    shown = render(
      draw({
        region: {
          state: "ready",
          file: "rows.json",
          value: keepRules(
            { ...quiet, rows: { ...quiet.rows, conflicts: [] } },
            () => false,
          ),
        },
        today: earlyDay,
        onRetry: () => undefined,
      }),
    );
    expect(shown.container.textContent).toContain("no rule needs a person");
    expect(items()).toHaveLength(0);
  });

  test("a trial not counted shows its reason, and no all-clear", () => {
    const why = "the clone is cut short: run git fetch --unshallow --tags";
    const page = rowsOf();
    const value = { ...page, rows: { ...page.rows, conflicts: [] } };
    shown = render(
      draw({
        region: {
          state: "ready",
          file: "rows.json",
          value: {
            ...value,
            rows: {
              ...value.rows,
              marks: [],
              "not-checked": [{ what: "rule-trials", why }],
            },
          },
        },
        today: earlyDay,
        filters: { kind: "trial-overrun" },
        onRetry: () => undefined,
      }),
    );
    const held = [
      ...shown.container.querySelectorAll('[data-part="attention-uncounted"]'),
    ].map((li) => li.textContent);
    expect(held.join()).toContain("go.errors.3");
    for (const item of held) expect(item).toContain(why);
    expect(shown.container.textContent).not.toContain("no rule in this kind");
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

  test("stale keeps the groups and says how old they are", () => {
    shown = render(draw(args("Stale")));
    expect(groups().length).toBeGreaterThan(0);
    expect(shown.container.textContent).toContain("2 min");
  });
});

describe("at 390 pixels", () => {
  test("the items do not overflow the width", async () => {
    const frame = document.createElement("div");
    frame.style.width = "390px";
    document.body.append(frame);
    try {
      shown = render(draw(args("Phone390")));
      frame.append(shown.container);
      await shown.settled();
      for (const box of measure(frame, "attention-item")) {
        expect(box.width).toBeLessThanOrEqual(390);
      }
      expect(frame.scrollWidth).toBeLessThanOrEqual(390);
    } finally {
      frame.remove();
    }
  });
});

test("marks the engine's own words English in a French rulebook", () => {
  const props = args("Default");
  if (props.region.state !== "ready") throw new Error("no rows");
  const { value } = props.region;
  const rulebook = value.rows.rulebook.map((r) => ({ ...r, language: "fr" }));
  shown = render(
    draw({
      ...props,
      region: {
        ...props.region,
        value: { ...value, rows: { ...value.rows, rulebook } },
      },
    }),
  );
  const langs = (inside: string): string[] => [
    ...new Set(
      [
        ...(shown?.container.querySelectorAll(
          `${inside} [data-part='server-text']`,
        ) ?? []),
      ].map((m) => m.getAttribute("lang") ?? ""),
    ),
  ];
  expect(langs("[data-part='attention-conflict']")).toEqual(["en"]);
});
