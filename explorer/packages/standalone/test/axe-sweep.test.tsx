// The accessibility sweep: the standalone app's twelve views by
// their addresses, in both themes, at 1440 and 390 px, each through the
// accessibility engine with the whole page's rules on. What it finds is held
// against explorer/accessibility-known.yaml, which only shrinks. The stories
// cover each view's other states (core/views/stories.test.tsx). The same
// pages are then drawn with their text spacing raised, where nothing may cut
// its text off (web.accessibility.6; zoom is page.test.ts's).
// Holds web.accessibility.1.
import { load } from "js-yaml";
import type { ReactElement } from "react";
import { flushSync } from "react-dom";
import type { Root } from "react-dom/client";
import { rootIn } from "../../core/test/root.ts";
import { page, userEvent } from "vitest/browser";
import {
  onTestFinished,
  afterAll,
  afterEach,
  beforeAll,
  describe,
  expect,
  test,
} from "vitest";
import * as z from "zod";
import knownText from "../../../accessibility-known.yaml?raw";
import { findings, type Settled } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { schemes, sizes, widthsOf, matrix } from "../../core/test/matrix.ts";
import { viewIds } from "../src/views.ts";
import { measured, weighed } from "../../core/test/contrast.ts";
import { trapped } from "../../core/test/trapped.ts";
import { HereUnavailablePage } from "../src/here-absent.tsx";
import {
  addresses,
  close,
  draw,
  open,
  views,
  type View,
} from "./open-view.tsx";

const widths = widthsOf("axe-sweep");

/** The rows the list may hold: a fix lowers it with its row, nothing raises it. */
const most = 0;

const RowSchema = z.strictObject({
  view: z.string(),
  theme: z.enum(themes),
  width: z.literal(widths),
  rule: z.string(),
  owner: z.string().min(1),
  // A public number, or the words explorer/rules.yaml uses for a private one.
  ticket: z.string().regex(/^(#\d+|on the private tracker)$/),
  end: z.date(),
});
type Row = z.infer<typeof RowSchema>;
const ListSchema = z.strictObject({ rows: z.array(RowSchema) });

/** The list's rows: one without an owner, a ticket or an end is refused. */
const listed = (text: string): Row[] => ListSchema.parse(load(text)).rows;

type Found = Pick<Row, "view" | "theme" | "width" | "rule">;
const key = (f: Found): string =>
  `${f.view} ${f.theme} ${String(f.width)}: ${f.rule}`;

/** The rows whose end has passed: each excuses nothing any more. */
const expired = (rows: readonly Row[], now: Date): string[] =>
  rows
    .filter((r) => r.end.getTime() + 86_400_000 <= now.getTime())
    .map((r) => `ended: ${key(r)}`);

/** What one page's findings and the list disagree on. */
function against(
  rows: readonly Row[],
  at: Omit<Found, "rule">,
  found: readonly string[],
): string[] {
  const here = rows.filter(
    (r) => r.view === at.view && r.theme === at.theme && r.width === at.width,
  );
  return [
    ...found
      .filter((rule) => !here.some((r) => r.rule === rule))
      .map((rule) => `new: ${key({ ...at, rule })}`),
    ...here
      .filter((r) => !found.includes(r.rule))
      .map((r) => `gone, remove its row: ${key(r)}`),
  ];
}

const rows = listed(knownText);

afterEach(() => {
  close();
  delete document.documentElement.dataset["theme"];
});
afterAll(async () => {
  await page.viewport(414, 896);
});

describe("the sweep", () => {
  test("covers the eleven views and the here view", () => {
    expect([...views].sort()).toEqual(Object.keys(matrix.screens).sort());
  });

  test("the known list names only its pages, and does not grow", () => {
    expect(rows.filter((r) => !(r.view in addresses))).toEqual([]);
    expect(rows).toHaveLength(most);
  });

  test("no row of the known list has passed its end", () => {
    expect(expired(rows, new Date())).toEqual([]);
  });

  for (const view of views) {
    for (const theme of schemes) {
      for (const width of widths) {
        test(`${view} in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          await open(view);
          // The shell has not put the theme back to its own.
          expect(document.documentElement.dataset["theme"]).toBe(theme);
          const found = await findings("page", measured);
          expect(against(rows, { view, theme, width }, found)).toEqual([]);
          expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
            width,
          );
        });
      }
    }
  }
});

/** The iframe entry draws the eleven views, with no here (compose-embed.ts).
 * Nothing on these pages is excused: the known list is the standalone's. */
describe("the sweep in embed mode", () => {
  for (const view of viewIds) {
    for (const theme of schemes) {
      for (const width of widths) {
        test(`${view} embedded in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          await open(view, { embed: true });
          expect(document.documentElement.dataset["theme"]).toBe(theme);
          expect(document.querySelector("[data-shell][data-embed]")).not.toBe(
            null,
          );
          expect(await findings("page", measured)).toEqual([]);
          expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
            width,
          );
        });
      }
    }
  }
});

/** The pages that draw no view: an address no route has, and a search its
 * route refuses, each in the shell and in the iframe entry's embed mode. */
describe("the sweep of the pages with no view", () => {
  const pages = [
    { name: "not found", address: "#/no-such-page", drawn: "not-found" },
    { name: "a refused search", address: "#/rules?nope=1", drawn: "error" },
  ] as const;

  for (const { name, address, drawn } of pages) {
    for (const embed of [false, true]) {
      for (const theme of schemes) {
        for (const width of widths) {
          test(`${name}${embed ? " embedded" : ""} in ${theme} at ${String(width)}`, async () => {
            await page.viewport(width, 900);
            document.documentElement.dataset["theme"] = theme;
            draw(address, { embed });
            await expect
              .poll(() => document.querySelector(`[data-view="${drawn}"]`), {
                timeout: 10_000,
              })
              .not.toBe(null);
            expect(await findings("page", measured)).toEqual([]);
            expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
              width,
            );
          });
        }
      }
    }
  }

  test("is of the matrix's pages", () => {
    expect([...pages.map((p) => p.name), "here unavailable"]).toEqual(
      matrix.noView,
    );
  });

  // The iframe entry's page for #/here is in its own build (compose-embed.ts),
  // so it is drawn alone here, not through the router.
  for (const theme of schemes) {
    for (const width of widths) {
      test(`here unavailable in ${theme} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        document.documentElement.dataset["theme"] = theme;
        const main = document.createElement("main");
        document.body.append(main);
        const alone = rootIn(main);
        try {
          flushSync(() => {
            alone.render(<HereUnavailablePage />);
          });
          expect(await findings("view", measured)).toEqual([]);
        } finally {
          alone.unmount();
          main.remove();
        }
      });
    }
  }
});

/** The engine leaves every open combobox's aria-controls undecided: settled
 * only when the list it names is on the page. */
const controlled = (rule: string, element: Element): boolean =>
  rule === "aria-valid-attr-value" &&
  document.getElementById(element.getAttribute("aria-controls") ?? "") !== null;

/** Clicks what the selector names, once it is drawn. */
async function click(selector: string): Promise<void> {
  await expect
    .poll(() => document.querySelector(selector), { timeout: 10_000 })
    .not.toBe(null);
  const control = document.querySelector(selector);
  if (control !== null) await userEvent.click(control);
}

const sheetTrigger = "[data-part='filter-sheet'] > [data-region='trigger']";
const sheet = "[data-part='filter-sheet'][data-region='sheet']";

/** Every overlay a full page opens: what is pressed, and what then shows. The
 * sheet's trigger is drawn only at the narrow width, the bar's facets only at
 * the wide one. */
const overlays: readonly Readonly<{
  name: string;
  view: View;
  width: number;
  press: readonly string[];
  shows: string;
}>[] = [
  {
    name: "a facet's list",
    view: "rules",
    width: sizes.wide,
    press: [".gr-facet-trigger"],
    shows: ".gr-facet-popup",
  },
  {
    name: "a facet's list in the sheet",
    view: "rules",
    width: sizes.phone,
    press: [sheetTrigger, `${sheet} .gr-facet-trigger`],
    shows: ".gr-facet-popup",
  },
  ...(["rules", "standing", "tools"] as const).map((view) => ({
    name: "the filter sheet",
    view,
    width: sizes.phone,
    press: [sheetTrigger],
    shows: sheet,
  })),
  ...widths.map((width) => ({
    name: "a tool's panel",
    view: "tools" as const,
    width,
    press: ["[data-region='tools'] tbody button"],
    shows: "[data-part='side-panel']",
  })),
];

describe("the sweep with an overlay open", () => {
  beforeAll(() => {
    // Base UI waits a frame for an exit animation neither has (journey.test.tsx).
    Reflect.set(globalThis, "BASE_UI_ANIMATIONS_DISABLED", true);
  });
  afterAll(() => {
    Reflect.deleteProperty(globalThis, "BASE_UI_ANIMATIONS_DISABLED");
  });

  for (const { name, view, width, press, shows } of overlays) {
    for (const theme of schemes) {
      test(`${view} with ${name} in ${theme} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        document.documentElement.dataset["theme"] = theme;
        await open(view);
        for (const selector of press) await click(selector);
        await expect
          .poll(() => document.querySelector(shows), { timeout: 10_000 })
          .not.toBe(null);
        const settled: Settled = (rule, element) =>
          measured(rule, element) || controlled(rule, element);
        let found = await findings("page", settled);
        // Behind a modal dialog the engine cannot tell whether a hidden
        // control is still reached: Tab is pressed to decide it (trapped.ts).
        if (found.includes("aria-hidden-focus (incomplete)")) {
          const kept = await trapped();
          found = await findings(
            "page",
            (rule, element) => settled(rule, element) || kept(rule, element),
          );
        }
        expect(found).toEqual([]);
      });
    }
  }
});

/** WCAG 1.4.12's raised spacing, forced over every rule of the page. */
const spacing = `* { line-height: 1.5 !important; letter-spacing: 0.12em !important;
  word-spacing: 0.16em !important }
p { margin-block-end: 2em !important }`;

/** Shortened to nothing on purpose: drawn for a screen reader, which reads it
 * whole. The graph's labels are shortened by their own code, not cut by a box,
 * and are in full in the table under it. */
const unseen = ".gr-hidden, [data-part='list-table'] thead";

const cuts = (overflow: string): boolean =>
  overflow === "hidden" || overflow === "clip";

/** A drawing's text that reaches past the drawing, which cuts it there. */
function outside(el: Element): boolean {
  if (!(el instanceof SVGTextElement)) return false;
  const drawing = el.ownerSVGElement;
  if (drawing === null || !cuts(getComputedStyle(drawing).overflowX)) {
    return false;
  }
  const box = drawing.getBoundingClientRect();
  const text = el.getBoundingClientRect();
  return (
    text.left < box.left - 1 ||
    text.right > box.right + 1 ||
    text.top < box.top - 1 ||
    text.bottom > box.bottom + 1
  );
}

/** The elements whose own box cuts their text off, by tag and words. */
function clipped(): string[] {
  return [...document.body.querySelectorAll("*")]
    .filter((el) => {
      if (el.closest(unseen) !== null) return false;
      if (el.textContent.trim() === "") return false;
      const style = getComputedStyle(el);
      return (
        (cuts(style.overflowY) && el.scrollHeight > el.clientHeight + 1) ||
        (cuts(style.overflowX) && el.scrollWidth > el.clientWidth + 1) ||
        outside(el)
      );
    })
    .map((el) => `${el.localName}: ${el.textContent.trim().slice(0, 40)}`);
}

describe("raised text spacing", () => {
  let sheet: HTMLStyleElement | undefined;
  afterEach(() => {
    sheet?.remove();
    sheet = undefined;
  });
  function raise(): void {
    sheet = document.createElement("style");
    sheet.textContent = spacing;
    document.head.append(sheet);
  }

  for (const view of views) {
    for (const width of widths) {
      test(`${view} at ${String(width)} cuts no text off`, async () => {
        await page.viewport(width, 900);
        await open(view);
        raise();
        expect(clipped()).toEqual([]);
      });
    }
  }

  test("a box too low for its raised lines is found", async () => {
    await page.viewport(sizes.phone, 900);
    await open("rules");
    const box = document.createElement("div");
    const low = document.createElement("style");
    low.textContent =
      ".plant-low { overflow: hidden; block-size: 2.6em; line-height: 1.2 }";
    box.className = "plant-low";
    box.append("first line", document.createElement("br"), "second line");
    document.querySelector("main")?.append(low, box);
    expect(clipped()).toEqual([]);
    raise();
    expect(clipped()).toEqual(["div: first linesecond line"]);
    low.remove();
    box.remove();
  });
});

describe("plants", () => {
  test("a combobox naming no list is not settled", () => {
    const box = document.createElement("button");
    box.setAttribute("aria-controls", "no-such-list");
    expect(controlled("aria-valid-attr-value", box)).toBe(false);
  });

  const row = `{ view: rules, theme: dark, width: ${String(sizes.phone)}, rule: label, owner: o, ticket: "#1", end: 2027-01-31 }`;
  const at = { view: "rules", theme: "dark", width: sizes.phone } as const;

  let added: Root | undefined;
  let sheet: HTMLStyleElement | undefined;
  afterEach(() => {
    added?.unmount();
    added = undefined;
    sheet?.remove();
    sheet = undefined;
  });

  async function planted(plant: ReactElement): Promise<string[]> {
    await open("rules");
    sheet = document.createElement("style");
    sheet.textContent = `.plant-faint { color: #999; background: #aaa }
      .plant-gradient { color: #777; background: linear-gradient(#000, #fff) }`;
    document.head.append(sheet);
    const at = document.createElement("div");
    document.querySelector("main")?.append(at);
    added = rootIn(at);
    flushSync(() => {
      added?.render(plant);
    });
    return findings("page", measured);
  }

  test.each([
    {
      name: "a missing label",
      plant: <input type="text" />,
      rule: "label",
      also: [
        'name, none: <input type="text">',
        'label, none seen: <input type="text">',
      ],
    },
    {
      name: "a low-contrast pair",
      plant: <p className="plant-faint">faint words</p>,
      rule: "color-contrast",
    },
    {
      name: "a contrast the engine cannot measure",
      plant: <p className="plant-gradient">words over a gradient</p>,
      rule: "color-contrast (incomplete)",
    },
    {
      name: "a nested control",
      plant: (
        <div role="button" tabIndex={0}>
          <a href="#/rules">inside</a>
        </div>
      ),
      rule: "nested-interactive",
    },
  ])("$name is found", async ({ plant, rule, also = [] }) => {
    expect(against([], at, await planted(plant))).toEqual(
      [rule, ...also].map((found) => `new: rules dark 390: ${found}`),
    );
  });

  test.each([
    { view: "relations", pair: ".gr-relations-svg text { fill: #bbb }" },
    {
      view: "relations",
      pair: ".gr-relations-svg text { fill-opacity: 0.1 }",
    },
  ] as const)(
    "a faint pair the engine cannot measure on $view is found",
    async ({ view, pair }) => {
      await open(view);
      sheet = document.createElement("style");
      sheet.textContent = pair;
      document.head.append(sheet);
      expect(await findings("page", measured)).toContain(
        "color-contrast (incomplete)",
      );
    },
  );

  test("an undecided pair is measured only for a reason on the list", () => {
    const at = document.createElement("div");
    // A good pair, a bad pair, and a pair on no one ground.
    const nodes = [
      ["black", "white"],
      ["darkgray", "silver"],
      ["gray", "linear-gradient(black, white)"],
    ].map(([ink = "", ground = ""]) => {
      const p = document.createElement("p");
      p.style.color = ink;
      p.style.background = ground;
      p.textContent = "words";
      at.append(p);
      return p;
    });
    document.body.append(at);
    onTestFinished(() => {
      at.remove();
    });
    expect(nodes.map((el) => weighed(el, "layout", ["layout"]))).toEqual([
      "met",
      "broken",
      "open",
    ]);
    expect(nodes.map((el) => weighed(el, "other", ["layout"]))).toEqual([
      "open",
      "open",
      "open",
    ]);
  });

  test("a pair is measured only where nothing lies over its text", () => {
    const at = document.createElement("div");
    at.style.cssText =
      "position: fixed; inset: 0 auto auto 0; z-index: 9999; inline-size: 300px";
    document.body.append(at);
    onTestFinished(() => {
      at.remove();
    });
    const pair = (into: ParentNode, css: string): HTMLElement => {
      const box = document.createElement("div");
      const p = document.createElement("p");
      box.style.cssText =
        "position: relative; background: #fff; padding-block: 2em";
      p.style.cssText = `margin: 0; color: #000; ${css}`;
      p.textContent = "good words";
      box.append(p);
      into.append(box);
      return p;
    };
    const covered = pair(at, "background: #fff");
    const over = document.createElement("div");
    over.style.cssText = "position: absolute; inset: 0; background: #000";
    covered.after(over);
    // Taller than its own box, and on its ancestor's ground.
    const tall = pair(at, "font-size: 20px; line-height: 0.8");
    const words = document.createRange();
    words.selectNodeContents(tall);
    expect(words.getBoundingClientRect().height).toBeGreaterThan(
      tall.getBoundingClientRect().height,
    );
    const host = document.createElement("div");
    at.append(host);
    const shadowed = pair(host.attachShadow({ mode: "open" }), "");
    expect(
      [covered, tall, shadowed].map((el) => weighed(el, "layout", ["layout"])),
    ).toEqual(["open", "met", "met"]);
    over.remove();
    expect(weighed(covered, "layout", ["layout"])).toBe("met");
  });

  test("a pair below the window is measured where it is, and put back", () => {
    const below = document.createElement("div");
    below.style.cssText = "margin-block-start: 5000px; background: #fff";
    const pane = document.createElement("div");
    pane.style.cssText = "block-size: 80px; overflow: auto";
    const box = document.createElement("div");
    box.style.cssText = "position: relative; margin-block: 200px";
    const p = document.createElement("p");
    p.style.cssText = "margin: 0; color: #000; background: #fff";
    p.textContent = "good words";
    box.append(p);
    pane.append(box);
    below.append(pane);
    document.body.append(below);
    onTestFinished(() => {
      below.remove();
    });
    expect(p.getBoundingClientRect().top).toBeGreaterThan(window.innerHeight);
    const where = (): number[] => [window.scrollY, pane.scrollTop];
    const before = where();
    expect(weighed(p, "layout", ["layout"])).toBe("met");
    expect(where()).toEqual(before);
    const over = document.createElement("div");
    over.style.cssText = "position: absolute; inset: 0; background: #000";
    box.append(over);
    expect(weighed(p, "layout", ["layout"])).toBe("open");
    over.remove();
    p.style.color = "lightgray";
    expect(weighed(p, "layout", ["layout"])).toBe("broken");
    expect(where()).toEqual(before);
  });

  test.each(["owner", "ticket", "end"])(
    "a row with no %s is refused",
    (field) => {
      const without = row.replace(new RegExp(`, ${field}: [^,}]+`), "");
      expect(without).not.toBe(row);
      expect(() => listed(`rows: [${without}]`)).toThrow(field);
    },
  );

  test("a row is refused from the day after its end", () => {
    const ending = listed(`rows: [${row}]`);
    expect(expired(ending, new Date("2027-01-31T23:00:00Z"))).toEqual([]);
    expect(expired(ending, new Date("2027-02-01T00:00:00Z"))).toEqual([
      "ended: rules dark 390: label",
    ]);
  });

  test("a row that matches nothing is refused", () => {
    expect(against(listed(`rows: [${row}]`), at, [])).toEqual([
      "gone, remove its row: rules dark 390: label",
    ]);
  });
});
