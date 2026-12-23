// Every view at phone width, in a real browser, both engines (web.layout.1,
// web.layout.2): each story of each view, and each state of the rule page,
// drawn in a viewport of 320 and of 390 pixels in both themes. The viewport
// itself is narrowed, so the stylesheets' @media conditions hold as they do
// on a phone. Nothing scrolls the page sideways and no named part reaches
// past either edge, which is how a cut row shows when an ancestor clips it.
// The text that may be long (a rule statement, a tool entry key) is drawn at
// length at 320 in each state that shows it.
import { createElement, type ReactElement } from "react";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { sizes, widthsOf } from "../test/matrix.ts";
import { render, themes, type Rendered } from "../test/render.tsx";
import type { DataState } from "../data/index.ts";
import type { Meta, Story } from "../parts/stories.ts";
import * as attention from "./attention/attention.stories.tsx";
import * as changelog from "./changelog/changelog.stories.tsx";
import * as coverage from "./coverage/coverage.stories.tsx";
import * as health from "./health/health.stories.tsx";
import * as relations from "./relations/relations.stories.tsx";
import { RuleRegion } from "./rule/rule.tsx";
import * as rulebooks from "./rulebooks/rulebooks.stories.tsx";
import { RulesView } from "./rules/rules-view.tsx";
import * as rules from "./rules/rules-view.stories.tsx";
import * as standing from "./standing/standing.stories.tsx";
import * as terms from "./terms/terms.stories.tsx";
import { snapshot, rowsOf } from "./terms/fixture.ts";
import { toolsView } from "./tools/model/selectors.ts";
import { ToolsBody } from "./tools/tools.tsx";
import * as tools from "./tools/tools.stories.tsx";

type Page = ReturnType<typeof rowsOf>;
type Case = Readonly<{ name: string; ui: () => ReactElement }>;

/** Each story of a view, as a case drawn from its component and its args. */
function storied<P extends object>(
  meta: Meta<P>,
  stories: Readonly<Record<string, Story<P>>>,
): Case[] {
  return Object.entries(stories).map(([name, story]) => ({
    name,
    ui: () => createElement(meta.component, story.args),
  }));
}

const none = (): void => undefined;
const file = "rows.json";

/** Each state a data region has, over `value` where it holds one. */
function regions<T>(value: T): readonly (readonly [string, DataState<T>])[] {
  return [
    ["Ready", { state: "ready", file, value }],
    ["Loading", { state: "loading", file }],
    ["Empty", { state: "empty", file, why: "no-rows" }],
    ["Missing", { state: "empty", file, why: "missing", retry: true }],
    ["Error", { state: "error", file, cause: snapshot(), retry: true }],
    [
      "Stale",
      {
        state: "stale",
        file,
        value,
        ageMs: 120_000,
        cause: snapshot(),
        retry: true,
      },
    ],
    ["Disconnected", { state: "disconnected", file, at: 0, retry: true }],
  ];
}

// The one rule of the fixture every case of the rule page draws.
const ruleId = rowsOf().rows.rules[0]?.id ?? "";

function rulePage(page: Page): Case[] {
  return regions(page).map(([name, region]) => ({
    name,
    ui: () =>
      createElement(RuleRegion, {
        region,
        id: ruleId,
        onRetry: none,
      }),
  }));
}

// A statement of many words and a key of one unbroken run: the two shapes
// that push a row past the width when nothing wraps them.
const longWords = Array.from(
  { length: 40 },
  (_, i) => `consequential${String(i)}`,
).join(" ");
const longRun = `settings.${"linters-settings.errorlint.".repeat(6)}comparison`;

/** The fixture with every rule statement and every tool entry key at length. */
function long(): Page {
  const page = rowsOf();
  const { rows } = page;
  return {
    ...page,
    rows: {
      ...rows,
      "rule-prose": rows["rule-prose"].map((r) => ({
        ...r,
        statement: longWords,
      })),
      bindings: rows.bindings.map((b) => ({ ...b, entry: longRun })),
      "rule-bindings": rows["rule-bindings"].map((b) => ({
        ...b,
        key: longRun,
      })),
      "coverage-entries": rows["coverage-entries"].map((b) => ({
        ...b,
        entry: longRun,
      })),
    },
  };
}

const { default: attentionMeta, ...attentionStories } = attention;
const { default: changelogMeta, ...changelogStories } = changelog;
const { default: coverageMeta, ...coverageStories } = coverage;
const { default: healthMeta, ...healthStories } = health;
const { default: relationsMeta, ...relationsStories } = relations;
const { default: rulebooksMeta, ...rulebooksStories } = rulebooks;
const { default: rulesMeta, ...rulesStories } = rules;
const { default: standingMeta, ...standingStories } = standing;
const { default: termsMeta, ...termsStories } = terms;
const { default: toolsMeta, ...toolsStories } = tools;

const views: readonly (readonly [string, Case[]])[] = [
  ["attention", storied(attentionMeta, attentionStories)],
  ["changelog", storied(changelogMeta, changelogStories)],
  ["coverage", storied(coverageMeta, coverageStories)],
  ["health", storied(healthMeta, healthStories)],
  ["relations", storied(relationsMeta, relationsStories)],
  ["rule", rulePage(rowsOf())],
  ["rulebooks", storied(rulebooksMeta, rulebooksStories)],
  ["rules", storied(rulesMeta, rulesStories)],
  ["standing", storied(standingMeta, standingStories)],
  ["terms", storied(termsMeta, termsStories)],
  ["tools", storied(toolsMeta, toolsStories)],
];

// The long text, in every state of the three views that show it.
const longCases: readonly (readonly [string, Case[]])[] = [
  ["rule", rulePage(long())],
  [
    "rules",
    regions(long().rows).map(([name, region]) => ({
      name,
      ui: () =>
        createElement(RulesView, {
          region,
          filters: {},
          onFilters: none,
          onRetry: none,
        }),
    })),
  ],
  [
    "tools",
    regions(toolsView(long())).map(([name, state]) => ({
      name,
      ui: () =>
        createElement(ToolsBody, {
          state,
          query: {},
          onQuery: none,
          onRetry: none,
        }),
    })),
  ],
];

/** What reaches past the viewport: the page's own scroll, and each named part beyond an edge. */
export function overflow(width: number): string[] {
  const found: string[] = [];
  const page = document.documentElement.scrollWidth;
  if (page > width) found.push(`the page scrolls to ${String(page)}`);
  for (const el of document.querySelectorAll<HTMLElement>("[data-part]")) {
    const box = el.getBoundingClientRect();
    if (box.width === 0 || box.height === 0) continue;
    // A visually hidden part is one pixel, clipped, and drawn nowhere.
    if (box.width <= 1 && box.height <= 1) continue;
    if (box.left < -1 || box.right > width + 1) {
      found.push(
        `${el.dataset["part"] ?? ""} spans ${String(Math.round(box.left))} to ${String(Math.round(box.right))}`,
      );
    }
  }
  return found;
}

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

async function check(
  cases: Case[],
  theme: (typeof themes)[number],
  width: number,
): Promise<string[]> {
  await page.viewport(width, 800);
  const found: string[] = [];
  for (const c of cases) {
    shown = render(c.ui(), { theme });
    await shown.settled();
    found.push(...overflow(width).map((o) => `${c.name}: ${o}`));
    shown.unmount();
    shown = undefined;
  }
  return found;
}

describe("the overflow check", () => {
  test("fails a row wider than the viewport, and passes one that wraps", async () => {
    await page.viewport(sizes.reflow, 800);
    const wide = document.createElement("p");
    wide.dataset["part"] = "plant";
    wide.style.width = "400px";
    // A part with no height is skipped as drawn nowhere: the plant holds a word.
    wide.textContent = "plant";
    document.body.append(wide);
    try {
      expect(overflow(320)).toContainEqual(
        expect.stringMatching(/^plant spans -?\d+ to \d+$/),
      );
      wide.style.width = "";
      wide.textContent = longWords;
      expect(overflow(320)).toEqual([]);
    } finally {
      wide.remove();
    }
  });
});

for (const width of widthsOf("narrow")) {
  for (const theme of themes) {
    describe(`at ${String(width)} pixels in ${theme}`, () => {
      for (const [view, cases] of views) {
        test(`${view}: no state reaches past the width`, async () => {
          expect(await check(cases, theme, width)).toEqual([]);
        });
      }
    });
  }
}

for (const theme of themes) {
  describe(`long text at 320 pixels in ${theme}`, () => {
    for (const [view, cases] of longCases) {
      test(`${view}: every state holds the long text within the width`, async () => {
        expect(await check(cases, theme, sizes.reflow)).toEqual([]);
      });
    }
  });
}
