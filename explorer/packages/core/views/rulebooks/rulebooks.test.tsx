// The rulebooks view in a real browser, both engines: the same
// component renders with no provider, in both themes, at 1440 and at 390 pixels
// width; every state it declares draws; the chain shows the parent, this
// rulebook and the import with their pins; the view names no project that pins
// the chain.
import axe from "axe-core";
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { measure, targetsBelowFloor } from "../../test/measure.ts";
import { render, themes, type Rendered } from "../../test/render.tsx";
import { fixturePage } from "./fixture.ts";
import * as stories from "./rulebooks.stories.tsx";
import { RulebooksRegion, type RulebooksRegionProps } from "./rulebooks.tsx";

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
const args = (name: string): RulebooksRegionProps => {
  const found = Object.entries(table).find(([n]) => n === name)?.[1].args;
  const { region, onRetry } = found ?? {};
  if (!region || !onRetry) {
    throw new Error(`${name} has no args`);
  }
  return { region, onRetry };
};
const draw = (props: RulebooksRegionProps): ReactElement =>
  createElement(RulebooksRegion, props);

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
          "Rulebooks",
        );
        expect(await violations()).toEqual([]);
        expect(targetsBelowFloor(document.body)).toEqual([]);
      });
    }
  }
});

const boxes = (): Element[] => [
  ...(shown?.container.querySelectorAll('[data-part="rulebooks-box"]') ?? []),
];

describe("the default story", () => {
  test("shows the parent, this rulebook and the import with their pins", () => {
    shown = render(draw(args("Default")));
    expect(boxes().map((b) => b.getAttribute("data-role"))).toEqual([
      "parent",
      "this",
      "import",
    ]);
    const text = boxes().map((b) => b.textContent ?? "");
    expect(text[0]).toContain("fixture-parent");
    expect(text[0]).toContain("0.9.0");
    expect(text[1]).toContain("fixture-base");
    expect(text[1]).toContain("1.2.0");
    expect(text[2]).toContain("fixture-other");
    expect(text[2]).toContain("ui");
  });

  test("draws each import's fingerprint", () => {
    shown = render(draw(args("Default")));
    const hash = fixturePage.rows.imports[0]?.content_hash ?? "";
    expect(hash).toMatch(/^t2:[0-9a-f]{64}$/);
    expect(
      shown.container.querySelector('[data-part="rulebooks-hash"]')
        ?.textContent,
    ).toBe(`fingerprint: ${hash}`);
  });

  const withPage = (page: typeof fixturePage): RulebooksRegionProps => ({
    ...args("Default"),
    region: { state: "ready", file: "rows.json", value: page },
  });
  const withRows = (
    rows: Partial<typeof fixturePage.rows>,
  ): RulebooksRegionProps =>
    withPage({ ...fixturePage, rows: { ...fixturePage.rows, ...rows } });
  const maps = (): string =>
    shown?.container.querySelector('[data-part="rulebooks-maps"]')
      ?.textContent ?? "";

  test("says an import with no part written takes every part", () => {
    shown = render(draw(withRows({ "import-parts": [] })));
    const imports = shown.container.querySelector(
      '[data-part="rulebooks-imports"]',
    );
    expect(imports?.textContent).toContain("every part");
    expect(boxes()[2]?.textContent).toContain("every part");
  });

  test("says so when the rows name no rulebook", () => {
    shown = render(draw(withRows({ identity: [] })));
    expect(shown.container.textContent).toContain("no rulebook");
    expect(boxes()).toHaveLength(0);
  });

  test("says there is no release yet, and draws no error", () => {
    shown = render(
      draw(
        withPage({
          ...fixturePage,
          documents: {
            changelog: [],
            health: [],
            proof: [],
            rule_maps: [],
            presets: [],
            checkers: [],
          },
        }),
      ),
    );
    expect(boxes()).toHaveLength(3);
    expect(maps()).toContain("no release yet");
    expect(shown.container.querySelector("button")).toBeNull();
  });

  test("says a release with no rule map has none", () => {
    shown = render(
      draw(
        withPage({
          ...fixturePage,
          documents: {
            ...fixturePage.documents,
            rule_maps: [],
            health: [{ name: "completeness", value: 1, reason: "" }],
          },
        }),
      ),
    );
    expect(maps()).toContain("No rulebook maps its rules onto this one.");
  });

  test("the rule map shows kept, tighter, weaker, gone and new", () => {
    shown = render(draw(args("Default")));
    const map = shown.container.querySelector('[data-part="rulebooks-map"]');
    expect(map?.textContent).toContain("fixture-other");
    expect(map?.textContent).toContain(
      "1 kept, 1 tighter, 1 weaker, 1 gone, 0 new",
    );
  });

  test("shows governance and a licence per kind", () => {
    shown = render(draw(args("Default")));
    const governance = shown.container.querySelector(
      '[data-part="rulebooks-governance"]',
    );
    expect(governance?.textContent).toContain("proposals");
    expect(governance?.textContent).toContain("180");
    const licences = shown.container.querySelector(
      '[data-part="rulebooks-licences"]',
    );
    expect(licences?.textContent).toContain("CC-BY-4.0");
    expect(licences?.textContent).toContain("Apache-2.0");
    expect(licences?.textContent).toContain("MIT");
  });

  test("names no project that pins the chain", () => {
    shown = render(draw(args("Default")));
    const text = (shown.container.textContent ?? "").toLowerCase();
    expect(text).not.toContain("project");
    expect(text).not.toContain("withdrawn");
  });
});

describe("the other states", () => {
  test("loading says so and draws no chain", () => {
    shown = render(draw(args("Loading")));
    expect(shown.container.querySelector('[role="status"]')).not.toBeNull();
    expect(boxes()).toHaveLength(0);
  });

  test("empty says no rulebook", () => {
    shown = render(draw(args("Empty")));
    expect(shown.container.textContent).toContain("no rulebook");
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

  test("stale keeps the chain and says how old it is", () => {
    shown = render(draw(args("Stale")));
    expect(boxes().length).toBeGreaterThan(0);
    expect(shown.container.textContent).toContain("2 min");
  });
});

describe("at 390 pixels", () => {
  test("the chain does not overflow the width", async () => {
    const frame = document.createElement("div");
    frame.style.width = "390px";
    document.body.append(frame);
    try {
      shown = render(draw(args("Phone390")));
      frame.append(shown.container);
      await shown.settled();
      for (const box of measure(frame, "rulebooks-box")) {
        expect(box.width).toBeLessThanOrEqual(390);
      }
      expect(frame.scrollWidth).toBeLessThanOrEqual(390);
    } finally {
      frame.remove();
    }
  });
});
