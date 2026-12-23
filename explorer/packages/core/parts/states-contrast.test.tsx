// Contrast under a pointer and with focus, on every control the parts' stories
// draw, in both themes (web.accessibility.14). The other sweeps read a page at
// rest. A press adds no style of its own (parts-css.test.ts holds that no
// style names :active), so what is pressed looks as it does under the pointer.
import { createElement, type ReactElement } from "react";
import { userEvent } from "vitest/browser";
import { afterEach, describe, expect, test } from "vitest";
import { contrastOf } from "../test/axe.ts";
import { render, themes, type Rendered } from "../test/render.tsx";
import { catalogue } from "./catalogue.ts";

const controls =
  'a[href], button, input, select, textarea, summary, [role="tab"], [role="option"], [tabindex]:not([tabindex="-1"])';

/** Controls that would be painted alike, so that one of them is measured. */
function kindOf(el: Element): string {
  return [
    el.localName,
    el.getAttribute("class"),
    el.getAttribute("data-part"),
    el.closest("[data-part]")?.getAttribute("data-part"),
    el.closest("[data-role]")?.getAttribute("data-role"),
    el.getAttribute("aria-selected"),
    el.getAttribute("aria-pressed"),
    el.getAttribute("aria-current"),
  ].join(" ");
}

/** Whether a pointer at the element's middle reaches it: what lies behind an
 * open dialog, or is drawn for a reader of the page alone, is under no pointer. */
function reachable(el: Element): boolean {
  if (el.matches(":disabled") || el.closest("[inert]") !== null) return false;
  el.scrollIntoView({ block: "center", behavior: "instant" });
  const box = el.getBoundingClientRect();
  if (box.width <= 1 || box.height <= 1) return false;
  const hit = document.elementFromPoint(
    box.left + box.width / 2,
    box.top + box.height / 2,
  );
  return el.contains(hit);
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null;
const isComponent = (
  value: unknown,
): value is (props: Record<string, unknown>) => ReactElement =>
  typeof value === "function";

type Found = Readonly<{ kind: string; state: string; found: string[] }>;

/** Measures each kind of control on the page under the pointer and with focus. */
async function measureStates(seen: Set<string>): Promise<Found[]> {
  const broken: Found[] = [];
  for (const el of document.querySelectorAll<HTMLElement>(controls)) {
    const kind = kindOf(el);
    if (seen.has(kind) || !reachable(el)) continue;
    seen.add(kind);
    await userEvent.hover(el);
    const hovered = await contrastOf(el);
    if (hovered.length > 0) {
      broken.push({ kind, state: "hover", found: hovered });
    }
    await userEvent.unhover(el);
    el.focus();
    const focused = await contrastOf(el);
    if (focused.length > 0) {
      broken.push({ kind, state: "focus", found: focused });
    }
    el.blur();
  }
  return broken;
}

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

describe.each(themes)("the parts' controls in %s", (theme) => {
  const seen = new Set<string>();
  for (const [part, module] of Object.entries(catalogue)) {
    test(`${part} keeps its contrast under the pointer and with focus`, async () => {
      const meta: unknown = module["default"];
      const component = isRecord(meta) ? meta["component"] : undefined;
      if (!isComponent(component)) throw new Error(`${part} has no component`);
      const broken: Found[] = [];
      for (const [name, story] of Object.entries<unknown>(module)) {
        if (name === "default") continue;
        const args = isRecord(story) ? story["args"] : undefined;
        if (!isRecord(args)) throw new Error(`${name} has no args`);
        shown = render(createElement(component, args), { theme });
        await shown.settled();
        broken.push(...(await measureStates(seen)));
        shown.unmount();
        shown = undefined;
      }
      expect(broken).toEqual([]);
    });
  }

  test("measured a button, a link and a tab", () => {
    const kinds = [...seen];
    for (const tag of ["button ", "a ", "tab"]) {
      expect(kinds.some((kind) => kind.includes(tag))).toBe(true);
    }
  });
});

describe("plants", () => {
  test.each(["hover", "focus"])(
    "a colour too faint under %s alone is found",
    async (state) => {
      const sheet = document.createElement("style");
      sheet.textContent = `.plant { color: #000; background: #fff; }
.plant:${state} { color: #ccc; }`;
      document.head.append(sheet);
      shown = render(
        <button type="button" className="plant">
          words
        </button>,
      );
      await shown.settled();
      const plant = document.querySelector(".plant");
      if (plant === null) throw new Error("the plant is not drawn");
      expect(await contrastOf(plant)).toEqual([]);
      const broken = await measureStates(new Set());
      sheet.remove();
      expect(broken.map((b) => [b.state, b.found])).toEqual([
        [state, ["color-contrast"]],
      ]);
    },
  );
});
