// No view wraps the header, a list table or a record section in a surface of
// its own (web.parts.4): from each of them up to the view, nothing paints a
// ground, a border or a shadow round it. Every story of every page is drawn.
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import * as here from "../../standalone/src/here/here.stories.tsx";
import { render, type Rendered } from "../test/render.tsx";
import { viewStories } from "../test/view-stories.ts";

/** A view's header, a list table and a record section. */
const bare = 'h1, header, [data-part="list-table"], [data-part^="rule-"]';

// The rules page names its root by its part.
const roots = '[data-view], [data-part="rules-view"]';

/** What the browser computes for a ground nobody painted. */
function clear(): string {
  const probe = document.body.appendChild(document.createElement("div"));
  const colour = getComputedStyle(probe).backgroundColor;
  probe.remove();
  return colour;
}

function paints(el: Element): boolean {
  const style = getComputedStyle(el);
  const sides = ["top", "right", "bottom", "left"].filter(
    (side) =>
      style.getPropertyValue(`border-${side}-style`) !== "none" &&
      parseFloat(style.getPropertyValue(`border-${side}-width`)) > 0,
  );
  return (
    style.backgroundColor !== clear() ||
    style.backgroundImage !== "none" ||
    style.boxShadow !== "none" ||
    // A rule on one side parts two things; a box goes round one.
    sides.length === 4
  );
}

/** The surfaces drawn round the page's bare things, each by its opening tag. */
function wrapped(): { found: string[]; seen: number } {
  const found = new Set<string>();
  const things = document.querySelectorAll(`:is(${roots}) :is(${bare})`);
  for (const thing of things) {
    let at = thing.parentElement;
    while (at !== null) {
      if (paints(at)) found.add(at.outerHTML.replace(/>[\s\S]*/, ">"));
      if (at.matches(roots)) break;
      at = at.parentElement;
    }
  }
  return { found: [...found], seen: things.length };
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null;
const isComponent = (
  value: unknown,
): value is (props: Record<string, unknown>) => ReactElement =>
  typeof value === "function";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

describe("no view wraps the header, a list table or a record section", () => {
  for (const [view, module] of Object.entries({ ...viewStories, here })) {
    test(`on the ${view} view, in every story`, async () => {
      const meta = module["default"];
      const component = isRecord(meta) ? meta["component"] : undefined;
      if (!isComponent(component)) throw new Error("no component");
      let seen = 0;
      for (const [name, story] of Object.entries<unknown>(module)) {
        if (name === "default") continue;
        const args = isRecord(story) ? story["args"] : undefined;
        if (!isRecord(args)) throw new Error(`${name} has no args`);
        shown = render(createElement(component, args));
        await shown.settled();
        const drawn = wrapped();
        seen += drawn.seen;
        expect(drawn.found).toEqual([]);
        shown.unmount();
        shown = undefined;
      }
      expect(seen).toBeGreaterThan(0);
    });
  }

  test.each([
    ["a border", { border: "1px solid red" }],
    ["a ground", { background: "red" }],
    ["a shadow", { boxShadow: "0 0 1px red" }],
  ])("plant: %s round a table is found", async (_, paint) => {
    shown = render(
      <section data-view="plant">
        <div className="wrap">
          <div data-part="list-table">words</div>
        </div>
      </section>,
    );
    await shown.settled();
    const wrap = document.querySelector<HTMLElement>(".wrap");
    Object.assign(wrap?.style ?? {}, paint);
    const { found } = wrapped();
    expect(found).toHaveLength(1);
    expect(found[0]).toMatch(/^<div class="wrap"/);
  });
});
