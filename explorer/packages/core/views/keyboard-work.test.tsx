// Every control of the parts and the views does its work by keyboard alone
// (web.accessibility.13). A control's work under a pointer is its click, so
// each kind of control the stories draw is focused and pressed with the keys
// its pattern takes, and must answer with that click; and nothing that invites
// a pointer may be drawn outside a control. The arrows and Escape of tabs,
// dialogs and sheets are held in their parts' own tests.
import { createElement, type ReactElement } from "react";
import { userEvent } from "vitest/browser";
import { afterEach, describe, expect, onTestFinished, test } from "vitest";
import { render, type Rendered } from "../test/render.tsx";
import { catalogue } from "../parts/catalogue.ts";
import * as here from "../../standalone/src/here/here.stories.tsx";
import { viewStories } from "../test/view-stories.ts";

const modules: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  ...catalogue,
  ...Object.fromEntries(
    Object.entries({ ...viewStories, here }).map(([view, module]) => [
      `the ${view} view`,
      module,
    ]),
  ),
};

const clicked =
  'a[href], button, summary, input[type="checkbox"], input[type="radio"], [role="button"], [role="link"], [role="tab"], [role="option"], [role="menuitem"]';
const controls = `${clicked}, input, select, textarea, label`;

/** The keys a control's pattern takes to do its work. */
function keysOf(el: Element): readonly string[] {
  if (el.matches('input[type="checkbox"], input[type="radio"]')) return [" "];
  if (el.matches('a[href], [role="link"]')) return ["{Enter}"];
  return ["{Enter}", " "];
}

function kindOf(el: Element): string {
  return [
    el.localName,
    el.getAttribute("role"),
    el.getAttribute("type"),
    el.getAttribute("class"),
    el.getAttribute("data-part"),
    el.closest("[data-part]")?.getAttribute("data-part"),
  ].join(" ");
}

/** The kinds of control on the page that a key does not click. */
async function deaf(seen: Set<string>): Promise<string[]> {
  const found: string[] = [];
  // The click is caught before the page hears it, so no control changes the
  // page under the sweep and no link leaves it.
  let clicks: EventTarget[] = [];
  const caught = (event: Event): void => {
    clicks.push(...event.composedPath().slice(0, 1));
    event.preventDefault();
    event.stopPropagation();
  };
  window.addEventListener("click", caught, true);
  try {
    for (const el of document.querySelectorAll<HTMLElement>(clicked)) {
      const kind = kindOf(el);
      // The library's focus guards are no controls: they pass focus on. Under
      // VoiceOver, WebKit on macOS, it names them buttons.
      const idle =
        ':disabled, [aria-disabled="true"], [data-base-ui-focus-guard]';
      if (seen.has(kind) || el.matches(idle)) continue;
      el.focus();
      // What an open dialog lies over takes no focus, and owes no key.
      if (document.activeElement !== el) continue;
      seen.add(kind);
      for (const key of keysOf(el)) {
        clicks = [];
        el.focus();
        await userEvent.keyboard(key);
        const answered = clicks.some(
          (at) => at instanceof Node && el.contains(at),
        );
        if (!answered) found.push(`${kind}: ${key}`);
      }
    }
  } finally {
    window.removeEventListener("click", caught, true);
  }
  return found;
}

/** What shows a pointer's hand and is no control, so no key reaches its work. */
function pointerOnly(): string[] {
  return [...document.querySelectorAll("body *")]
    .filter(
      (el) =>
        getComputedStyle(el).cursor === "pointer" &&
        el.closest(controls) === null &&
        el.querySelector(controls) === null,
    )
    .map((el) => el.outerHTML.slice(0, 120));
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

describe("the stories' controls work by keyboard alone", () => {
  const seen = new Set<string>();

  for (const [of, module] of Object.entries(modules)) {
    test(`in ${of}`, async () => {
      const meta = module["default"];
      const component = isRecord(meta) ? meta["component"] : undefined;
      if (!isComponent(component)) throw new Error("no component");
      const found: string[] = [];
      for (const [name, story] of Object.entries<unknown>(module)) {
        if (name === "default") continue;
        const args = isRecord(story) ? story["args"] : undefined;
        if (!isRecord(args)) throw new Error(`${name} has no args`);
        shown = render(createElement(component, args));
        await shown.settled();
        found.push(...pointerOnly(), ...(await deaf(seen)));
        shown.unmount();
        shown = undefined;
      }
      expect(found).toEqual([]);
    });
  }

  test("pressed a button, a link and a tab, in the parts and the views", () => {
    expect(Object.keys(modules).length).toBe(
      Object.keys(catalogue).length + 12,
    );
    const kinds = [...seen];
    for (const start of ["button ", "a ", " tab "]) {
      expect(kinds.some((kind) => kind.includes(start))).toBe(true);
    }
  });
});

describe("plants", () => {
  test("a button drawn without a key's work is found", async () => {
    // Made by hand, so no linter asks it for the key handler it lacks.
    shown = render(<div />);
    await shown.settled();
    const button = document.createElement("div");
    button.setAttribute("role", "button");
    button.tabIndex = 0;
    button.textContent = "words";
    document.body.append(button);
    onTestFinished(() => {
      button.remove();
    });
    expect((await deaf(new Set())).map((f) => f.split(": ")[1])).toEqual([
      "{Enter}",
      " ",
    ]);
  });

  test("a pointer's hand outside a control is found", async () => {
    const sheet = document.createElement("style");
    sheet.textContent = ".plant-hand { cursor: pointer; }";
    document.head.append(sheet);
    shown = render(<p className="plant-hand">words</p>);
    await shown.settled();
    expect(pointerOnly()).toEqual(['<p class="plant-hand">words</p>']);
    sheet.remove();
  });
});
