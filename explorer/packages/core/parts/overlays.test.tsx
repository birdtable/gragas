// Each overlay is modal to assistive technology: while it is open, all that is
// drawn beside it is hidden from the accessibility tree.
// Holds part of web.accessibility.11.
import { page } from "vitest/browser";
import { afterAll, afterEach, expect, test } from "vitest";
import type { ReactElement } from "react";
import { render, type Rendered } from "../test/render.tsx";
import { CommandPalette } from "./command-palette/command-palette.tsx";
import { Dialog } from "./dialog/dialog.tsx";
import { FilterSheet } from "./filter-sheet/filter-sheet.tsx";

let shown: Rendered | undefined;
let beside: HTMLElement | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
  beside?.remove();
  beside = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

const hidden = (element: Element): boolean =>
  element.getAttribute("aria-hidden") === "true" ||
  element.hasAttribute("inert");

// What a screen reader still reaches beside the overlay: every element next to
// the overlay or to one of its ancestors that holds something to read or press
// and is not hidden. The elements on the way up are the overlay's own path.
function reached(overlay: Element): string[] {
  const out: string[] = [];
  for (
    let at: Element = overlay;
    at !== document.body && at.parentElement !== null;
    at = at.parentElement
  ) {
    if (hidden(at)) out.push("the overlay itself is hidden");
    for (const sibling of at.parentElement.children) {
      if (sibling === at || hidden(sibling)) continue;
      const readable = [sibling, ...sibling.querySelectorAll("*")].filter(
        (e) =>
          (e.matches("button, a[href], input, select, textarea") ||
            [...e.childNodes].some(
              (n) => n.nodeType === Node.TEXT_NODE && n.textContent?.trim(),
            )) &&
          !e.matches("script, style") &&
          e.closest("[aria-hidden='true'], [inert]") === null &&
          e.checkVisibility({ visibilityProperty: true }),
      );
      out.push(...readable.map((e) => e.outerHTML.slice(0, 80)));
    }
  }
  return out;
}

async function open(overlay: ReactElement, part: string): Promise<Element> {
  beside = document.createElement("main");
  beside.innerText = "The page behind";
  document.body.append(beside);
  shown = render(
    <>
      <button type="button">Behind</button>
      {overlay}
    </>,
  );
  await shown.settled();
  const found = document.querySelector(part);
  if (found === null) throw new Error(`no ${part}`);
  return found;
}

const overlays: readonly (readonly [string, ReactElement, string])[] = [
  [
    "the dialog",
    <Dialog key="dialog" trigger="Open" title="Title" initiallyOpen>
      Body
    </Dialog>,
    "[data-part='dialog'][data-region='popup']",
  ],
  [
    "the command palette",
    <CommandPalette
      key="palette"
      trigger="Commands"
      commands={[{ id: "a", label: "Go" }]}
      onRun={() => undefined}
      initiallyOpen
    />,
    "[data-part='command-palette'][data-region='popup']",
  ],
  [
    "the filter sheet",
    <FilterSheet
      key="sheet"
      open
      count={0}
      onOpen={() => undefined}
      onClose={() => undefined}
    >
      <button type="button">enforced</button>
    </FilterSheet>,
    "[data-part='filter-sheet'][data-region='sheet']",
  ],
];

test.each(overlays)(
  "%s hides all beside it from assistive technology",
  async (_, overlay, part) => {
    await page.viewport(390, 800);
    expect(reached(await open(overlay, part))).toEqual([]);
  },
);

test("the walk sees what an open box leaves readable", async () => {
  const box = await open(
    <div role="dialog" data-testid="bare">
      Body
    </div>,
    "[data-testid='bare']",
  );
  expect(reached(box).join()).toContain("Behind");
  expect(reached(box).join()).toContain("The page behind");
});
