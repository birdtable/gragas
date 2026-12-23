// Everything a full page of the app opens: what is pressed, at which widths,
// and what then shows. The sheet's trigger is drawn only at the narrow width,
// the bar's facets only at the wide one. overlay-census.test.tsx holds the list
// to the pages.
import { expect } from "vitest";
import { userEvent } from "vitest/browser";
import { sizes } from "../../core/test/matrix.ts";
import type { View } from "./open-view.tsx";

const sheetTrigger = "[data-part='filter-sheet'] > [data-region='trigger']";
const sheet = "[data-part='filter-sheet'][data-region='sheet']";
const both = [sizes.wide, sizes.phone] as const;

export type Overlay = Readonly<{
  name: string;
  view: View;
  widths: readonly number[];
  press: readonly string[];
  shows: string;
}>;

export const overlays: readonly Overlay[] = [
  {
    name: "a facet's list",
    view: "rules",
    widths: [sizes.wide],
    press: [".gr-facet-trigger"],
    shows: ".gr-facet-popup",
  },
  {
    name: "a facet's list in the sheet",
    view: "rules",
    widths: [sizes.phone],
    press: [sheetTrigger, `${sheet} .gr-facet-trigger`],
    shows: ".gr-facet-popup",
  },
  ...(["rules", "standing", "tools"] as const).map((view) => ({
    name: "the filter sheet",
    view,
    widths: [sizes.phone],
    press: [sheetTrigger],
    shows: sheet,
  })),
  {
    name: "a tool's panel",
    view: "tools",
    widths: both,
    press: ["[data-region='tools'] tbody button"],
    shows: "[data-part='side-panel']",
  },
  {
    name: "a folded list",
    view: "tools",
    widths: both,
    press: ["details[data-region='fold'] > summary"],
    shows: "details[data-region='fold'][open] table",
  },
  {
    name: "the upstream rules",
    view: "coverage",
    widths: both,
    press: ["[data-part='coverage-upstream'] > button"],
    shows: "[data-part='coverage-upstream'] ul",
  },
  {
    name: "a node's neighbors",
    view: "relations",
    widths: both,
    press: ["[data-part='relations-entity'] > button[aria-expanded='false']"],
    shows: "[data-part='relations-entity'] > button[aria-expanded='true']",
  },
];

async function drawn(selector: string): Promise<Element> {
  await expect
    .poll(() => document.querySelector(selector), { timeout: 10_000 })
    .not.toBe(null);
  const found = document.querySelector(selector);
  if (found === null) throw new Error(`${selector} is gone`);
  return found;
}

/** Presses what opens the overlay on the page as drawn, and waits for it. */
export async function reveal({ press, shows }: Overlay): Promise<void> {
  for (const selector of press) await userEvent.click(await drawn(selector));
  await drawn(shows);
}
