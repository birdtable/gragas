// Every page keeps the archetype (web.parts.5): the app's one shell and header
// round it, its heading first, and a table only through the list part. A page
// that draws a shell, a header or a table of its own is red.
import { afterEach, describe, expect, test } from "vitest";
import { addresses, close, draw, views } from "./open-view.tsx";

afterEach(() => {
  close();
});

const count = (root: ParentNode, selector: string): number =>
  root.querySelectorAll(selector).length;

/** What on a drawn page is not the archetype's. */
function offArchetype(root: ParentNode): string[] {
  const out = (["[data-shell]", "[data-shell] > header", "main", "h1"] as const)
    .filter((selector) => count(root, selector) !== 1)
    .map((selector) => `${String(count(root, selector))} of ${selector}`);
  const pages = [...root.querySelectorAll("main > *")];
  const [first] = pages;
  if (pages.length !== 1 || first === undefined) out.push("not one page");
  else if (first.firstElementChild?.tagName !== "H1")
    out.push("the page does not begin with its heading");
  // The shell's header, a record's heading block and a side panel's are kept.
  const kept =
    "[data-shell] > header, article header, dialog header, [role=dialog] header";
  for (const header of root.querySelectorAll("header"))
    if (!header.matches(kept)) out.push("a header of its own");
  for (const table of root.querySelectorAll("table, [role=table], [role=grid]"))
    if (table.closest("[data-part=list-table]") === null)
      out.push("a table of its own");
  return out;
}

describe("every page keeps the archetype (web.parts.5)", () => {
  test.each(views)("%s", async (view) => {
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
    expect(offArchetype(document.body)).toEqual([]);
  });

  const page = (inside: string): string =>
    `<div data-shell=""><header></header><main><section><h1>A</h1>${inside}</section></main></div>`;
  const off = (html: string): string[] =>
    offArchetype(new DOMParser().parseFromString(html, "text/html").body);

  test("passes a page in the shell, its list in the list part", () => {
    const list = '<div data-part="list-table"><table></table></div>';
    expect(off(page(`${list}<article><header></header></article>`))).toEqual(
      [],
    );
  });

  test.each([
    ["a table of its own", page("<table></table>")],
    ["a grid of its own", page('<div role="grid"></div>')],
    ["a header of its own", page("<div><header></header></div>")],
    ["a shell of its own", page('<div data-shell=""></div>')],
    ["a second main", page("<main></main>")],
    ["a second heading", page("<h1>B</h1>")],
    ["no shell", "<main><section><h1>A</h1></section></main>"],
    [
      "something above the heading",
      '<div data-shell=""><header></header><main><section><p></p><h1>A</h1></section></main></div>',
    ],
  ])("fails %s", (_, html) => {
    expect(off(html)).not.toEqual([]);
  });
});
