// The accessibility sweep: the standalone app's twelve views by
// their addresses, in both themes, at 1440 and 390 px, each through the
// accessibility engine with the whole page's rules on. What it finds is held
// against explorer/accessibility-known.yaml, which only shrinks. The stories
// cover each view's other states (core/views/stories.test.tsx). The same
// pages are then drawn with their text spacing raised, where nothing may cut
// its text off (web.accessibility.6; zoom is page.test.ts's).
import { load } from "js-yaml";
import type { ReactElement } from "react";
import { flushSync } from "react-dom";
import { createRoot, type Root } from "react-dom/client";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import * as z from "zod";
import knownText from "../../../accessibility-known.yaml?raw";
import { findings } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { viewIds } from "../src/views.ts";
import { measured } from "../../core/test/contrast.ts";
import { addresses, close, open, views } from "./open-view.tsx";

const widths = [1440, 390] as const;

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
    expect(views).toHaveLength(12);
  });

  test("the known list names only its pages, and does not grow", () => {
    expect(rows.filter((r) => !(r.view in addresses))).toEqual([]);
    expect(rows).toHaveLength(most);
  });

  test("no row of the known list has passed its end", () => {
    expect(expired(rows, new Date())).toEqual([]);
  });

  for (const view of views) {
    for (const theme of themes) {
      for (const width of widths) {
        test(`${view} in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          await open(view);
          // The shell has not put the theme back to its own.
          expect(document.documentElement.dataset["theme"]).toBe(theme);
          const found = await findings("page", measured);
          expect(against(rows, { view, theme, width }, found)).toEqual([]);
        });
      }
    }
  }
});

/** The iframe entry draws the eleven views, with no here (compose-embed.ts).
 * Nothing on these pages is excused: the known list is the standalone's. */
describe("the sweep in embed mode", () => {
  for (const view of viewIds) {
    for (const theme of themes) {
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
        });
      }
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
    await page.viewport(390, 900);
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
  const row =
    '{ view: rules, theme: dark, width: 390, rule: label, owner: o, ticket: "#1", end: 2027-01-31 }';
  const at = { view: "rules", theme: "dark", width: 390 } as const;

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
    added = createRoot(at);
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
  ])("$name is found", async ({ plant, rule }) => {
    expect(against([], at, await planted(plant))).toEqual([
      `new: rules dark 390: ${rule}`,
    ]);
  });

  test.each([
    { view: "relations", pair: ".gr-relations-svg text { fill: #bbb }" },
    { view: "terms", pair: ".gr-terms-mark > [aria-hidden] { color: #ccc }" },
    {
      view: "relations",
      pair: ".gr-relations-svg text { fill-opacity: 0.1 }",
    },
    {
      view: "terms",
      // The form a faint ink would take in our CSS, where colour literals
      // are banned.
      pair: ".gr-terms-mark > [aria-hidden] { color: color-mix(in srgb, black 10%, transparent) }",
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
