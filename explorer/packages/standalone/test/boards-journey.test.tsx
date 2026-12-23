// The named parts against the boards' numbers (web.layout.1, #314): the shell in
// a real browser, both engines, at the boards' three widths. The numbers are
// the parts seed the boards are drawn from (explorer/core/parts.seed.yaml),
// read with a YAML parser, and the frame's own gutter, row and control heights,
// read from the board's frame element. A part the code draws under the board's
// name is held to the board's width and height; a part the board does not draw
// at a width is not drawn there. Counts follow the fixture, not the layout, and
// are named here rather than held. Where the code is not yet on the board, the
// kind of each difference is named in gaps and held as it is: a gap closed or a
// new one opened fails the check until the list says so. Every view of the seed
// is held to the frame; a view that draws no part under the board's name has no
// number of its own to hold.
// Holds part of web.parts.17.
import { fixtureDocuments } from "../../core/test/rows.ts";
import { documentBlocks, type DataSource } from "@gragas/core";
import { load } from "js-yaml";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import * as z from "zod";
import seedText from "../../../core/parts.seed.yaml?raw";
import phoneBoard from "../../../../docs/explorer-boards/canvas/RulesPhone.dc.html?raw";
import tabletBoard from "../../../../docs/explorer-boards/canvas/RulesTablet.dc.html?raw";
import desktopBoard from "../../../../docs/explorer-boards/canvas/RulesDesktop.dc.html?raw";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import type { Root } from "react-dom/client";
import { rootIn } from "../../core/test/root.ts";
import { mount, unmount } from "./app.tsx";

const widths = { phone: 390, tablet: 900, desktop: 1440 } as const;
type Width = keyof typeof widths;

const PerWidthSchema = z.union([
  z.number(),
  z.object({
    phone: z.number().nullable(),
    tablet: z.number().nullable(),
    desktop: z.number().nullable(),
  }),
]);
const SeedSchema = z.object({
  views: z.array(
    z.object({
      view: z.string(),
      parts: z.array(
        z.object({
          name: z.string(),
          measured: z.record(z.string(), z.unknown()).optional(),
        }),
      ),
    }),
  ),
});
const seed = SeedSchema.parse(load(seedText));

/** The numbers the code is held to: the box's own size. */
const geometry = new Set(["width", "height", "min-height"]);
/** The numbers that follow the fixture's data or name no box of their own. */
const unheld = new Set([
  "count",
  "groups",
  "rows",
  "columns",
  "links",
  // The import rows carry no name of their own, so no box answers to it.
  "row-min-height",
]);

/** The views whose parts the code draws under the board's names, each at its address and the part that says it has drawn. */
const views = [
  { view: "rules", hash: "#/rules", ready: "rules-count" },
  { view: "rulebooks", hash: "#/rulebooks", ready: "rulebooks-chain" },
  { view: "changelog", hash: "#/changelog", ready: "changelog-release" },
  {
    view: "relations",
    hash: "#/relations/rule/go.errors.1",
    ready: "relations-list",
  },
  { view: "rule", hash: "#/rules/go.errors.1", ready: "rule-statement" },
  { view: "standing", hash: "#/standing", ready: "stacked-standing-bar" },
  { view: "terms", hash: "#/terms", ready: "terms-term" },
  { view: "tools", hash: "#/tools", ready: "stacked-standing-bar" },
  { view: "coverage", hash: "#/coverage", ready: "coverage-tool" },
  { view: "health", hash: "#/health", ready: "health-tile" },
  { view: "attention", hash: "#/attention", ready: "attention-counts" },
  { view: "here", hash: "#/here", ready: "here-source" },
] as const;

/** The parts of the board each view draws under the same name in the code. */
const matched: Readonly<Record<string, readonly string[]>> = {
  rules: ["rules-count", "rules-filters"],
  rulebooks: [
    "rulebooks-chain",
    "rulebooks-imports",
    "rulebooks-map",
    "rulebooks-archived",
  ],
  changelog: [
    "changelog-release",
    "changelog-bump",
    "changelog-kind",
    "changelog-action",
  ],
  relations: [
    "relations-row",
    "relations-list",
    "relations-graph",
    "relations-node",
  ],
  here: ["here-source", "here-open"],
};

type Frame = Readonly<{ gutter: number; row: number; control: number }>;

/** The frame's own numbers, from the board's frame element as the browser parses it. */
function frameOf(board: string): Frame {
  const frame = new DOMParser()
    .parseFromString(board, "text/html")
    .querySelector<HTMLElement>("[data-part='frame']");
  const px = (name: string): number =>
    Number.parseFloat(frame?.style.getPropertyValue(name) ?? "");
  return { gutter: px("--gut"), row: px("--row"), control: px("--ctl") };
}

const frames: Readonly<Record<Width, Frame>> = {
  phone: frameOf(phoneBoard),
  tablet: frameOf(tabletBoard),
  desktop: frameOf(desktopBoard),
};

/** The number a part is held to at a width: null where the board does not draw it, undefined where it says nothing. */
function at(value: unknown, width: Width): number | null | undefined {
  const parsed = PerWidthSchema.safeParse(value);
  if (!parsed.success) return undefined;
  return typeof parsed.data === "number" ? parsed.data : parsed.data[width];
}

function partsOf(view: string): ReadonlyMap<string, Record<string, unknown>> {
  const entry = seed.views.find((v) => v.view === view);
  return new Map(
    (entry?.parts ?? []).map((p) => [p.name, p.measured ?? {}] as const),
  );
}

const blocks: HTMLScriptElement[] = [];

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

function open(hash: string): void {
  for (const { file, text } of fixtureDocuments()) inline(file, text);
  inline("report.json", reportText);
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  mount({ source });
}

let plantRoot: Root | undefined;
let plantHost: HTMLElement | undefined;
let plantSheet: HTMLStyleElement | undefined;

afterEach(() => {
  plantSheet?.remove();
  plantSheet = undefined;
  plantRoot?.unmount();
  plantHost?.remove();
  plantRoot = undefined;
  plantHost = undefined;
  unmount();
  for (const b of blocks.splice(0)) b.remove();
  window.location.hash = "";
});
afterAll(async () => {
  await page.viewport(414, 896);
});

const frame = (): Promise<void> =>
  new Promise((resolve) => {
    requestAnimationFrame(() => {
      resolve();
    });
  });

/** The drawn boxes of a named part: a part hidden or of no size is drawn nowhere. */
function drawn(name: string): DOMRect[] {
  return [...document.querySelectorAll<HTMLElement>(`[data-part="${name}"]`)]
    .map((el) => el.getBoundingClientRect())
    .filter((box) => box.width > 1 && box.height > 1);
}

const round = (n: number): string => String(Math.round(n));

/** A difference with its numbers taken out: which part is off and how, not by how much. */
const kindOf = (line: string): string => line.replace(/\d+/g, "#");

/** A button lower than the frame's control. */
const lowControl = "button: height #, a control's is at least #";
/** The named parts that reach into the frame's gutter. */
const past = (...names: string[]): string[] =>
  names.map((name) => `${name}: spans # to #, the gutter is #`);

/**
 * The kinds of difference the code still has from the boards, as the landing
 * run measured them in both engines: the shell's gutter is 16 at every width
 * (the boards' 24 at 900 and 40 at 1440), controls are 30 high (44, 44, 32),
 * relations rows 24 (64, 56, 52), the desktop's side columns (rules filters,
 * relations list) span the page, and the relations graph is drawn at phone
 * width with nodes sized to their text. The rulebooks page's import hash is
 * not on the boards: it came after them, and at 1440 it wraps to the import's
 * left edge, inside the shell's 16, not the board's 40. The views from rule on
 * were measured in Chromium alone when they were added.
 */
const gaps: Readonly<Record<Width, Record<string, readonly string[]>>> = {
  phone: {
    rules: [
      "button: height #, a control's is at least #",
      "input: height #, a control's is at least #",
      "rules-count: height #, the board's #",
      "rules-filters: width #, the board's #",
    ],
    rulebooks: ["rulebooks-map: width #, the board's #"],
    changelog: [],
    relations: [
      "button: height #, a control's is at least #",
      "relations-graph: drawn, the board does not draw it",
      "relations-node: drawn, the board does not draw it",
      "relations-row: height #, a row's is at least #",
      "relations-row: min-height #, the board's #",
    ],
    rule: [],
    standing: [lowControl],
    terms: [lowControl],
    tools: [lowControl],
    coverage: [],
    health: [],
    attention: [],
    here: ["here-open: height #, the board's #"],
  },
  tablet: {
    rules: [
      "button: height #, a control's is at least #",
      "input: height #, a control's is at least #",
      "rules-count: height #, the board's #",
      "rules-filters: width #, the board's #",
      "rules-view: spans # to #, the gutter is #",
    ],
    rulebooks: [
      "rulebooks-box: spans # to #, the gutter is #",
      "rulebooks-chain: spans # to #, the gutter is #",
      "rulebooks-chain: width #, the board's #",
      "rulebooks-governance: spans # to #, the gutter is #",
      "rulebooks-imports: spans # to #, the gutter is #",
      "rulebooks-licences: spans # to #, the gutter is #",
      "rulebooks-map: spans # to #, the gutter is #",
      "rulebooks-map: width #, the board's #",
      "rulebooks-maps: spans # to #, the gutter is #",
    ],
    changelog: [
      "changelog-bump: spans # to #, the gutter is #",
      "changelog-change: spans # to #, the gutter is #",
      "changelog-counts: spans # to #, the gutter is #",
      "changelog-filter: spans # to #, the gutter is #",
      "changelog-nothing-applied: spans # to #, the gutter is #",
      "changelog-release: spans # to #, the gutter is #",
      "link: spans # to #, the gutter is #",
    ],
    relations: [
      ...past("identifier"),
      "button: height #, a control's is at least #",
      "link: spans # to #, the gutter is #",
      "relations-center: spans # to #, the gutter is #",
      "relations-counts: spans # to #, the gutter is #",
      "relations-entity: spans # to #, the gutter is #",
      "relations-graph: height #, the board's #",
      "relations-graph: spans # to #, the gutter is #",
      "relations-graph: width #, the board's #",
      "relations-list: spans # to #, the gutter is #",
      "relations-list: width #, the board's #",
      "relations-node: height #, the board's #",
      "relations-node: width #, the board's #",
      "relations-row: height #, a row's is at least #",
      "relations-row: min-height #, the board's #",
      "relations-row: spans # to #, the gutter is #",
    ],
    rule: [
      ...past(
        "link",
        "rule",
        "rule-anatomy",
        "rule-binding",
        "rule-bindings",
        "rule-decision",
        "rule-decisions",
        "rule-history",
        "rule-relations",
        "rule-source",
        "rule-sources",
        "rule-statement",
        "rule-step",
        "rule-term",
        "rule-terms",
        "server-text",
      ),
    ],
    standing: [
      lowControl,
      ...past(
        "filter-bar",
        "filter-sheet",
        "stacked-standing-bar",
        "status-mark",
        "tile",
      ),
    ],
    terms: [lowControl, ...past("terms-counts", "terms-term")],
    tools: [
      lowControl,
      ...past("filter-bar", "filter-sheet", "list-table", "tile"),
    ],
    coverage: [
      lowControl,
      ...past(
        "coverage-part",
        "coverage-ratio",
        "coverage-ratios",
        "coverage-switch",
        "coverage-tool",
        "coverage-upstream",
        "link",
        "stacked-standing-bar",
        "status-mark",
      ),
    ],
    health: [
      ...past("dash", "health-changes", "health-set", "health-tile", "tile"),
    ],
    attention: [
      ...past(
        "attention-conflict",
        "attention-counts",
        "attention-filter",
        "attention-further",
        "attention-group",
        "attention-item",
        "attention-override-rate",
        "attention-today",
        "link",
        "server-text",
      ),
    ],
    here: [
      ...past("identifier"),
      "here-open: height #, the board's #",
      "here-source: width #, the board's #",
      ...past(
        "here-counts",
        "here-entries",
        "here-open",
        "here-rule",
        "here-rules",
        "here-source",
        "here-waiver",
        "here-waivers",
        "status-mark",
      ),
    ],
  },
  desktop: {
    rules: [
      "button: height #, a control's is at least #",
      "facet: spans # to #, the gutter is #",
      "filter-bar: spans # to #, the gutter is #",
      "input: height #, a control's is at least #",
      "list-table: spans # to #, the gutter is #",
      "rules-count: height #, the board's #",
      "rules-count: spans # to #, the gutter is #",
      "rules-filters: spans # to #, the gutter is #",
      "rules-filters: width #, the board's #",
      "rules-group: spans # to #, the gutter is #",
      "rules-view: spans # to #, the gutter is #",
    ],
    rulebooks: [
      "rulebooks-box: spans # to #, the gutter is #",
      "rulebooks-chain: spans # to #, the gutter is #",
      "rulebooks-chain: width #, the board's #",
      "rulebooks-governance: spans # to #, the gutter is #",
      "rulebooks-hash: spans # to #, the gutter is #",
      "rulebooks-imports: spans # to #, the gutter is #",
      "rulebooks-licences: spans # to #, the gutter is #",
      "rulebooks-map: spans # to #, the gutter is #",
      "rulebooks-map: width #, the board's #",
      "rulebooks-maps: spans # to #, the gutter is #",
    ],
    changelog: [
      "changelog-action: spans # to #, the gutter is #",
      "changelog-bump: spans # to #, the gutter is #",
      "changelog-change: spans # to #, the gutter is #",
      "changelog-counts: spans # to #, the gutter is #",
      "changelog-diff: spans # to #, the gutter is #",
      "changelog-filter: spans # to #, the gutter is #",
      "changelog-nothing-applied: spans # to #, the gutter is #",
      "changelog-release: spans # to #, the gutter is #",
      "link: spans # to #, the gutter is #",
    ],
    relations: [
      ...past("identifier"),
      "button: height #, a control's is at least #",
      "link: spans # to #, the gutter is #",
      "relations-center: spans # to #, the gutter is #",
      "relations-counts: spans # to #, the gutter is #",
      "relations-entity: spans # to #, the gutter is #",
      "relations-graph: height #, the board's #",
      "relations-graph: spans # to #, the gutter is #",
      "relations-list: spans # to #, the gutter is #",
      "relations-list: width #, the board's #",
      "relations-node: height #, the board's #",
      "relations-node: width #, the board's #",
      "relations-row: height #, a row's is at least #",
      "relations-row: min-height #, the board's #",
      "relations-row: spans # to #, the gutter is #",
    ],
    rule: [
      ...past("identifier"),
      ...past(
        "link",
        "rule",
        "rule-anatomy",
        "rule-binding",
        "rule-bindings",
        "rule-decision",
        "rule-decisions",
        "rule-history",
        "rule-id",
        "rule-relations",
        "rule-source",
        "rule-sources",
        "rule-statement",
        "rule-step",
        "rule-term",
        "rule-terms",
        "server-text",
      ),
    ],
    standing: [
      lowControl,
      ...past(
        "count",
        "filter-bar",
        "filter-sheet",
        "stacked-standing-bar",
        "status-mark",
        "tile",
      ),
    ],
    terms: [
      lowControl,
      ...past("terms-counts", "terms-definition", "terms-term"),
    ],
    tools: [
      lowControl,
      ...past(
        "count",
        "filter-bar",
        "filter-sheet",
        "list-table",
        "stacked-standing-bar",
        "tile",
      ),
    ],
    coverage: [
      lowControl,
      ...past(
        "coverage-part",
        "coverage-ratio",
        "coverage-ratios",
        "coverage-switch",
        "coverage-tool",
        "coverage-upstream",
        "link",
        "stacked-standing-bar",
        "status-mark",
      ),
    ],
    health: [
      ...past("dash", "health-changes", "health-set", "health-tile", "tile"),
    ],
    attention: [
      ...past(
        "attention-conflict",
        "attention-counts",
        "attention-date",
        "attention-filter",
        "attention-further",
        "attention-group",
        "attention-item",
        "attention-override-rate",
        "attention-owner",
        "attention-today",
        "link",
        "server-text",
      ),
    ],
    here: [
      ...past("identifier"),
      "here-open: height #, the board's #",
      "here-source: width #, the board's #",
      ...past(
        "here-counts",
        "here-entries",
        "here-open",
        "here-rule",
        "here-rules",
        "here-source",
        "here-waiver",
        "here-waivers",
        "status-mark",
      ),
    ],
  },
};

/** How each matched part differs from the board's numbers at a width. */
function againstSeed(view: string, width: Width): string[] {
  const off: string[] = [];
  const parts = partsOf(view);
  for (const name of matched[view] ?? []) {
    const measured = parts.get(name);
    if (measured === undefined) {
      off.push(`${name}: the seed does not name it`);
      continue;
    }
    const boxes = drawn(name);
    for (const [key, value] of Object.entries(measured)) {
      if (!geometry.has(key)) continue;
      const want = at(value, width);
      if (want === undefined) continue;
      if (want === null) {
        if (boxes.length > 0)
          off.push(`${name}: drawn, the board does not draw it`);
        continue;
      }
      if (boxes.length === 0) {
        off.push(`${name}: not drawn, the board's ${key} is ${String(want)}`);
        continue;
      }
      for (const box of boxes) {
        const got = key === "width" ? box.width : box.height;
        const fits =
          key === "min-height" ? got >= want - 0.5 : Math.abs(got - want) <= 1;
        if (!fits)
          off.push(
            `${name}: ${key} ${round(got)}, the board's ${String(want)}`,
          );
      }
    }
  }
  return off;
}

/** How the view's rows, controls and edges differ from the frame's numbers at a width. */
function againstFrame(width: Width): string[] {
  const off: string[] = [];
  const { gutter, row, control } = frames[width];
  const edge = widths[width];
  for (const el of document.querySelectorAll<HTMLElement>("main [data-part]")) {
    const box = el.getBoundingClientRect();
    if (box.width <= 1 || box.height <= 1) continue;
    const name = el.dataset["part"] ?? "";
    if (box.left < gutter - 1 || box.right > edge - gutter + 1) {
      off.push(
        `${name}: spans ${round(box.left)} to ${round(box.right)}, the gutter is ${String(gutter)}`,
      );
    }
    if (name.endsWith("-row") && box.height < row - 0.5) {
      off.push(
        `${name}: height ${round(box.height)}, a row's is at least ${String(row)}`,
      );
    }
  }
  const controls = document.querySelectorAll<HTMLElement>(
    "main :is(button, input, select, [role='button'], [role='combobox'])",
  );
  for (const el of controls) {
    const box = el.getBoundingClientRect();
    if (box.width <= 1 || box.height <= 1) continue;
    if (box.height < control - 0.5) {
      const name = el.dataset["part"] ?? el.tagName.toLowerCase();
      off.push(
        `${name}: height ${round(box.height)}, a control's is at least ${String(control)}`,
      );
    }
  }
  return off;
}

describe("the boards' numbers", () => {
  test("the checks fail a part off the board's numbers, and pass one on them", async () => {
    await page.viewport(widths.desktop, 900);
    plantHost = document.createElement("div");
    document.body.append(plantHost);
    plantRoot = rootIn(plantHost);
    plantSheet = document.createElement("style");
    plantSheet.textContent = `
      .plant { position: absolute; inset: 0 auto auto 0; width: 1440px; box-sizing: border-box; padding: 0 40px }
      .plant ul { width: 392px; margin: 0; padding: 0 }
      .plant .on { min-height: 52px }
      .plant .off { height: 30px }
      .plant button { height: 20px }
      .plant p { width: 1440px; margin: 0 }`;
    document.head.append(plantSheet);
    plantRoot.render(
      <main className="plant">
        <ul data-part="relations-list">
          <li className="on" data-part="relations-row">
            a
          </li>
          <li className="off" data-part="relations-row">
            b
          </li>
        </ul>
        <button type="button" data-part="plant-button">
          c
        </button>
        <p data-part="plant-wide">d</p>
      </main>,
    );
    await expect
      .poll(() => document.querySelector("[data-part='plant-wide']"))
      .not.toBeNull();
    await frame();
    expect(againstSeed("relations", "desktop")).toEqual([
      "relations-row: min-height 30, the board's 52",
      "relations-graph: not drawn, the board's width is 640",
      "relations-graph: not drawn, the board's height is 500",
      "relations-node: not drawn, the board's width is 112",
      "relations-node: not drawn, the board's height is 48",
    ]);
    expect(againstFrame("desktop")).toEqual([
      "relations-row: height 30, a row's is at least 52",
      "plant-wide: spans 40 to 1480, the gutter is 40",
      "plant-button: height 20, a control's is at least 32",
    ]);
  });

  test("are read from the seed and the frames", () => {
    expect(frames).toEqual({
      phone: { gutter: 16, row: 64, control: 44 },
      tablet: { gutter: 24, row: 56, control: 44 },
      desktop: { gutter: 40, row: 52, control: 32 },
    });
    for (const { view } of views) {
      const parts = partsOf(view);
      for (const name of matched[view] ?? []) {
        const keys = Object.keys(parts.get(name) ?? {});
        expect(keys.length, `${view} ${name}`).toBeGreaterThan(0);
        // Every number the seed gives a matched part is held here or named as unheld.
        expect(keys.filter((k) => !geometry.has(k) && !unheld.has(k))).toEqual(
          [],
        );
      }
    }
  });
});

for (const width of ["phone", "tablet", "desktop"] as const) {
  describe(`at ${String(widths[width])} pixels`, () => {
    for (const { view, hash, ready } of views) {
      test(`${view}: the named parts and the frame hold the board's numbers, short of the named gaps`, async () => {
        await page.viewport(widths[width], 900);
        open(hash);
        await expect
          .poll(() => document.querySelector(`[data-part="${ready}"]`))
          .not.toBeNull();
        await frame();
        await frame();
        const off = [...againstSeed(view, width), ...againstFrame(width)];
        expect([...new Set(off.map(kindOf))].sort()).toEqual(
          [...(gaps[width][view] ?? [])].sort(),
        );
      });
    }
  });
}
