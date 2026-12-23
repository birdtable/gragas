// The list the sweeps press (overlays.ts) against the pages themselves: on every
// view, at both widths, what says in the page that it opens something is in the
// list, and everything listed is drawn. A control that opens something and says
// nothing of it in the page cannot be found this way.
// Holds part of web.accessibility.5 and web.accessibility.6.
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { sizes } from "../../core/test/matrix.ts";
import { close, draw, open, views, type View } from "./open-view.tsx";
import { overlays, reveal, type Overlay } from "./overlays.ts";

const openers = [
  "[aria-expanded]",
  "[aria-haspopup]",
  "summary",
  "details:not(:has(> summary))",
  "[commandfor]",
  "[popovertarget]",
].join(", ");

const widths = [sizes.wide, sizes.phone] as const;

const visible = (el: Element): boolean =>
  el.checkVisibility({ visibilityProperty: true });

/** The openers drawn now that no listed overlay presses or shows. */
function unlisted(listed: readonly Overlay[]): string[] {
  const known = listed.flatMap((o) => [...o.press, o.shows]);
  return [...document.querySelectorAll(openers)]
    .filter((el) => visible(el) && !known.some((s) => el.matches(s)))
    .map((el) => el.outerHTML.slice(0, 160));
}

/** The listed overlays whose first control the page does not draw. */
function undrawn(listed: readonly Overlay[]): string[] {
  return listed
    .filter(
      ({ press: [first = ""] }) =>
        ![...document.querySelectorAll(first)].some(visible),
    )
    .map((o) => o.name);
}

const listedAt = (view: View, width: number): Overlay[] =>
  overlays.filter((o) => o.view === view && o.widths.includes(width));

afterEach(close);
afterAll(async () => {
  await page.viewport(414, 896);
});

describe("the census of what opens", () => {
  test("visits every width the list names", () => {
    expect(
      overlays
        .flatMap((o) => o.widths)
        .filter((w) => !widths.some((v) => v === w)),
    ).toEqual([]);
  });

  for (const view of views) {
    for (const width of widths) {
      test(`${view} at ${String(width)}`, async () => {
        await page.viewport(width, 900);
        const listed = listedAt(view, width);
        await open(view);
        await expect.poll(() => undrawn(listed)).toEqual([]);
        expect(unlisted(listed)).toEqual([]);
        for (const overlay of listed) {
          close();
          await open(view);
          await reveal(overlay);
          expect(unlisted(listed)).toEqual([]);
        }
      });
    }
  }

  for (const [name, address] of [
    ["not found", "#/no-such-page"],
    ["a refused search", "#/rules?nope=1"],
  ] as const) {
    for (const width of widths) {
      test(`${name} at ${String(width)} opens nothing`, async () => {
        await page.viewport(width, 900);
        draw(address);
        await expect
          .poll(() => document.querySelector("main h1"))
          .not.toBe(null);
        expect(unlisted([])).toEqual([]);
      });
    }
  }

  test("goes red for an opener the list lacks and for one nothing draws", async () => {
    await open("terms");
    const made = document.createElement("button");
    made.setAttribute("aria-haspopup", "menu");
    made.textContent = "made up";
    document.querySelector("main")?.append(made);
    expect(unlisted(listedAt("terms", sizes.wide))).toEqual([made.outerHTML]);
    made.remove();
    const absent: Overlay = {
      name: "made up",
      view: "terms",
      widths: [sizes.wide],
      press: ["[data-part='made-up']"],
      shows: "[data-part='made-up']",
    };
    expect(undrawn([absent])).toEqual(["made up"]);
  });
});
