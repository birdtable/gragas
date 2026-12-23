// What a test can hold of the screen-reader rule (web.accessibility.7): every
// picture has a name or is marked as decoration, no heading skips a level, and
// what is drawn stands in the order of the document. Each page, drawn ready, at
// a wide and a phone's width.
// Holds web.accessibility.3.
import { afterEach, describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { addresses, close, draw, views } from "./open-view.tsx";

afterEach(() => {
  close();
  document.querySelector("#planted")?.remove();
});

const tag = (element: Element): string => element.outerHTML.slice(0, 120);

const decoration = (element: Element): boolean =>
  element.closest('[aria-hidden="true"]') !== null ||
  element.matches('img[alt=""]');

function nameOf(picture: Element): string {
  const referred = (picture.getAttribute("aria-labelledby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id)?.textContent ?? "");
  return (
    referred.join("") ||
    (picture.getAttribute("aria-label") ??
      picture.getAttribute("alt") ??
      picture.querySelector(":scope > title")?.textContent ??
      "")
  ).trim();
}

function unnamed(root: Element): string[] {
  return [...root.querySelectorAll("img, svg, canvas, [role=img]")]
    .filter((picture) => !decoration(picture) && nameOf(picture) === "")
    .map((picture) => `a picture with no name: ${tag(picture)}`);
}

function skipped(root: Element): string[] {
  const found: string[] = [];
  let last = 0;
  for (const heading of root.querySelectorAll(
    "h1, h2, h3, h4, h5, h6, [role=heading]",
  )) {
    if (heading.closest('[aria-hidden="true"]') !== null) continue;
    const level = Number(
      heading.getAttribute("aria-level") ?? heading.tagName.slice(1),
    );
    if (!(level >= 1 && level <= last + 1))
      found.push(
        `a heading of level ${String(level)} after ${String(last)}: ${tag(heading)}`,
      );
    last = level;
  }
  return found;
}

/** The box of an element that stands in the flow and takes room. */
function placed(element: Element): DOMRect | undefined {
  const { position } = getComputedStyle(element);
  if (position === "absolute" || position === "fixed") return undefined;
  const box = element.getBoundingClientRect();
  return box.width > 1 && box.height > 1 ? box : undefined;
}

/** Each neighbour drawn before the one the document puts ahead of it: wholly
 * above it and not in a column to its right, or wholly left of it on its line.
 * A positive tab index, which reorders focus, counts too. */
function reordered(root: Element): string[] {
  const found: string[] = [];
  for (const parent of [root, ...root.querySelectorAll("*")]) {
    if (parent instanceof SVGElement) continue;
    if (Number(parent.getAttribute("tabindex")) > 0)
      found.push(`a tab index of its own: ${tag(parent)}`);
    let before: DOMRect | undefined;
    for (const child of parent.children) {
      const box = placed(child);
      if (box === undefined) continue;
      if (before !== undefined) {
        const above =
          box.bottom <= before.top + 1 && box.left < before.right - 1;
        const left =
          box.right <= before.left + 1 &&
          box.top < before.bottom - 1 &&
          box.bottom > before.top + 1;
        if (above || left) found.push(`drawn out of order: ${tag(child)}`);
      }
      before = box;
    }
  }
  return found;
}

const broken = (root: Element): string[] => [
  ...unnamed(root),
  ...skipped(root),
  ...reordered(root),
];

const widths = [
  [1440, 900],
  [390, 844],
] as const;

describe("every page reads in order (web.accessibility.7)", () => {
  test.each(views)("%s", async (view) => {
    for (const [width, height] of widths) {
      await page.viewport(width, height);
      draw(addresses[view]);
      await expect
        .poll(
          () =>
            document.querySelector<HTMLElement>("main [data-state]")?.dataset[
              "state"
            ],
          { timeout: 10_000 },
        )
        .toBe("ready");
      expect({ width, found: broken(document.body) }).toEqual({
        width,
        found: [],
      });
      close();
    }
  });

  const plant = (inside: string): string[] => {
    const host = document.createElement("div");
    host.id = "planted";
    const parsed = new DOMParser().parseFromString(inside, "text/html");
    host.append(...parsed.body.childNodes);
    document.body.append(host);
    return broken(host);
  };

  test("passes named pictures, decoration and levels in turn", () => {
    expect(
      plant(
        '<h1>A</h1><img alt="a chart" src="data:,"><svg aria-hidden="true"></svg><h2>B</h2><h3>C</h3><h2>D</h2><div style="display:flex"><p>1</p><p>2</p></div>',
      ),
    ).toEqual([]);
  });

  test.each([
    ["a picture with no alt", '<img src="data:,">'],
    ["a drawing with no name", "<svg></svg>"],
    ["an image role with no name", '<span role="img">*</span>'],
    ["a skipped level", "<h1>A</h1><h3>B</h3>"],
    ["a page that starts below the first level", "<h2>A</h2>"],
    [
      "a row drawn backwards",
      '<div style="display:flex;flex-direction:row-reverse"><p>1</p><p>2</p></div>',
    ],
    [
      "a column drawn by another order",
      '<div style="display:flex;flex-direction:column"><p style="order:2">1</p><p>2</p></div>',
    ],
    ["a tab index of its own", '<button tabindex="2">A</button>'],
  ])("fails %s", (_, html) => {
    expect(plant(html)).not.toEqual([]);
  });
});
