// The twelve views by keyboard (web.accessibility.13), light at 1440 and 390 px
// and dark at 1440 (the matrix's cut): Tab reaches every control the page draws, in the document's
// order, and goes on past the last, each stop draws the one focus ring, and
// nothing lies over the control that has focus. Then, with reduced motion asked
// for, nothing on any view, at rest or with what a press opens (overlays.ts),
// animates or moves (web.accessibility.5). What opens and activates is the
// journeys' and the parts' tests.
import type { ReactElement } from "react";
import { flushSync } from "react-dom";
import type { Root } from "react-dom/client";
import { rootIn } from "../../core/test/root.ts";
import { commands, page, server, userEvent } from "vitest/browser";
import {
  afterAll,
  afterEach,
  beforeAll,
  describe,
  expect,
  onTestFinished,
  test,
} from "vitest";
import { cells, sizes, widthsOf } from "../../core/test/matrix.ts";
import { tab } from "../../core/test/tab.ts";
import { close, open, views } from "./open-view.tsx";
import { overlays, reveal } from "./overlays.ts";

// WebKit on Windows passes over links with Tab, with Alt held too (run
// 51123107415), so no walk can be made there. Chromium on Windows and WebKit on
// Linux and macOS walk every view, and no Safari exists for Windows.
const noTabToLinks = server.browser === "webkit" && server.platform === "win32";

const widths = widthsOf("keyboard-sweep");
const drawings = cells("keyboard-sweep");

const name = (el: Element | null): string =>
  el === null
    ? "nothing"
    : `${el.localName} "${(el.getAttribute("aria-label") ?? el.textContent).trim().slice(0, 40)}"`;

/** The controls the page draws, in the document's order. */
function controls(): HTMLElement[] {
  return [
    ...document.body.querySelectorAll<HTMLElement>(
      "a[href], button, input, select, textarea, summary, [tabindex]",
    ),
  ].filter(
    (el) =>
      el.tabIndex >= 0 &&
      !el.matches(":disabled") &&
      el.closest("[inert]") === null &&
      el.checkVisibility({ visibilityProperty: true }),
  );
}

/** Whether an ancestor that clips cuts into the ring, 4 px out from the box. */
function clipped(el: Element): boolean {
  const box = el.getBoundingClientRect();
  for (
    let at = el.parentElement;
    at !== null && at !== document.body;
    at = at.parentElement
  ) {
    const { overflowX, overflowY } = getComputedStyle(at);
    const edge = at.getBoundingClientRect();
    const left = edge.left + at.clientLeft;
    const top = edge.top + at.clientTop;
    const across =
      overflowX !== "visible" &&
      (box.left - 4 < left - 0.5 ||
        box.right + 4 > left + at.clientWidth + 0.5);
    const down =
      overflowY !== "visible" &&
      (box.top - 4 < top - 0.5 || box.bottom + 4 > top + at.clientHeight + 0.5);
    if (across || down) return true;
  }
  return false;
}

/** What is wrong with the stop that has focus: its ring, or what covers it. */
function faults(el: HTMLElement): string[] {
  const out: string[] = [];
  // A control hidden from sight draws its ring on the label that stands for it.
  const seen = (el.matches("input.gr-hidden") && el.closest("label")) || el;
  const style = getComputedStyle(seen);
  const probe = document.createElement("span");
  probe.style.setProperty("color", "var(--gr-focus)");
  document.body.append(probe);
  const token = getComputedStyle(probe).color;
  probe.remove();
  if (
    style.outlineStyle !== "solid" ||
    style.outlineWidth !== "2px" ||
    style.outlineColor !== token
  ) {
    out.push(`no focus ring: ${name(el)}`);
  }
  if (!seen.checkVisibility({ opacityProperty: true })) {
    out.push(`not drawn: ${name(el)}`);
  }
  if (clipped(seen)) out.push(`ring clipped: ${name(el)}`);
  // The first box: a link that wraps has no text at the middle of its bounds.
  const box = seen.getClientRects()[0];
  const top =
    box === undefined
      ? null
      : document.elementFromPoint(
          box.left + box.width / 2,
          box.top + box.height / 2,
        );
  if (top === null || !seen.contains(top)) {
    out.push(`covered: ${name(el)} by ${name(top)}`);
  }
  return out;
}

/** Tab from before the first control to past the last, and what went wrong. */
async function walk(): Promise<string[]> {
  const expected = controls();
  const before = document.createElement("button");
  const after = document.createElement("button");
  before.textContent = "before the page";
  after.textContent = "after the page";
  document.body.prepend(before);
  document.body.append(after);
  const out = expected
    .filter((el) => el.tabIndex > 0)
    .map((el) => `a tab order of its own: ${name(el)}`);
  try {
    before.focus();
    for (const want of [...expected, after]) {
      await tab();
      const at = document.activeElement;
      if (at !== want) {
        out.push(`Tab went to ${name(at)}, not ${name(want)}`);
        break;
      }
      // The page scrolls a new stop into sight as it draws its next frame.
      await new Promise(requestAnimationFrame);
      if (want !== after) out.push(...faults(want));
    }
  } finally {
    before.remove();
    after.remove();
  }
  return out;
}

/** Everything that animates, moves or scrolls smoothly. */
function moving(): string[] {
  const out = document
    .getAnimations()
    .map((a) => `running: ${a.constructor.name}`);
  for (const el of document.querySelectorAll("*")) {
    for (const pseudo of [null, "::before", "::after"]) {
      const style = getComputedStyle(el, pseudo);
      const slow = style.transitionDuration
        .split(",")
        .some((d) => Number.parseFloat(d) > 0.01);
      if (
        slow ||
        style.animationName !== "none" ||
        style.scrollBehavior === "smooth"
      ) {
        out.push(`moves: ${name(el)}${pseudo ?? ""}`);
      }
    }
  }
  return out;
}

afterEach(() => {
  close();
  delete document.documentElement.dataset["theme"];
});
afterAll(async () => {
  await page.viewport(414, 896);
});

// The skip's own watch, on a page of nothing of ours: Tab, or Tab with Alt
// held, reaches its one link. Expected to fail where the walks are skipped, so
// a pin that mends either press turns it red; then the skip, this mark and the
// note in tools.yaml go together. The button is its control: an expected failure
// hides any other error too, and the same presses reach a button everywhere.
describe("a plain page", () => {
  async function reaches(tag: "a" | "button"): Promise<boolean> {
    const sheets = [...document.styleSheets].filter((s) => !s.disabled);
    for (const s of sheets) s.disabled = true;
    const start = document.createElement("div");
    start.tabIndex = -1;
    const target = document.createElement(tag);
    target.textContent = "target";
    if (target instanceof HTMLAnchorElement) target.href = "#target";
    document.body.replaceChildren(start, target);
    onTestFinished(() => {
      start.remove();
      target.remove();
      for (const s of sheets) s.disabled = false;
    });
    for (const press of ["{Tab}", "{Alt>}{Tab}{/Alt}"]) {
      start.focus();
      await userEvent.keyboard(press);
      if (document.activeElement === target) return true;
    }
    return false;
  }

  test("Tab reaches its link", { fails: noTabToLinks }, async () => {
    expect(await reaches("a")).toBe(true);
  });

  test("Tab reaches its button", async () => {
    expect(await reaches("button")).toBe(true);
  });
});

describe("by keyboard", () => {
  for (const view of views) {
    for (const { theme, width } of drawings) {
      test.skipIf(noTabToLinks)(
        `${view} in ${theme} at ${String(width)}`,
        async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          await open(view);
          expect(controls().length).toBeGreaterThan(0);
          expect(await walk()).toEqual([]);
        },
      );
    }
  }

  test("one Escape closes a facet's list, the next the sheet under it", async () => {
    // Base UI waits a frame for an exit animation neither has (journey.test.tsx).
    Reflect.set(globalThis, "BASE_UI_ANIMATIONS_DISABLED", true);
    onTestFinished(() => {
      Reflect.deleteProperty(globalThis, "BASE_UI_ANIMATIONS_DISABLED");
    });
    await page.viewport(sizes.phone, 800);
    await open("rules");
    const sheet = (): Element | null =>
      document.querySelector("[data-part='filter-sheet'][data-region='sheet']");
    // The list stays in the page once opened; its control says when it is shut.
    const list = (): Element | null =>
      document.querySelector("[role='combobox'][aria-expanded='true']");
    const press = async (selector: string): Promise<void> => {
      document.querySelector<HTMLElement>(selector)?.focus();
      await userEvent.keyboard("{Enter}");
    };
    await press("[data-part='filter-sheet'] > [data-region='trigger']");
    await expect.poll(sheet).not.toBeNull();
    await press("[data-region='sheet'] [role='combobox']");
    await expect.poll(list).not.toBeNull();
    await userEvent.keyboard("{Escape}");
    await expect.poll(list).toBeNull();
    expect(sheet()).not.toBeNull();
    await userEvent.keyboard("{Escape}");
    await expect.poll(sheet).toBeNull();
  });
});

describe("with reduced motion", () => {
  beforeAll(async () => {
    await commands.reducedMotion(true);
  });
  afterAll(async () => {
    await commands.reducedMotion(false);
  });

  for (const view of views) {
    for (const width of widths) {
      test(`${view} at ${String(width)} holds still`, async () => {
        await page.viewport(width, 900);
        await open(view);
        expect(matchMedia("(prefers-reduced-motion: reduce)").matches).toBe(
          true,
        );
        expect(moving()).toEqual([]);
      });
    }
  }
});

// What a press opens holds still too. No animation is switched off for the
// test here: one the page really runs is what is looked for.
describe("an open overlay with reduced motion", () => {
  beforeAll(async () => {
    await commands.reducedMotion(true);
  });
  afterAll(async () => {
    await commands.reducedMotion(false);
  });

  for (const overlay of overlays) {
    for (const width of overlay.widths) {
      test(`${overlay.view} with ${overlay.name} at ${String(width)} holds still`, async () => {
        await page.viewport(width, 900);
        await open(overlay.view);
        await reveal(overlay);
        expect(moving()).toEqual([]);
      });
    }
  }
});

describe("plants", () => {
  let added: Root | undefined;
  let sheet: HTMLStyleElement | undefined;
  let host: HTMLElement | undefined;
  afterEach(() => {
    added?.unmount();
    host?.remove();
    sheet?.remove();
    added = undefined;
    host = undefined;
    sheet = undefined;
  });

  async function planted(plant: ReactElement, css: string): Promise<void> {
    await page.viewport(sizes.wide, 900);
    await open("rules");
    sheet = document.createElement("style");
    sheet.textContent = css;
    host = document.createElement("div");
    document.head.append(sheet);
    document.querySelector("main")?.append(host);
    added = rootIn(host);
    flushSync(() => {
      added?.render(plant);
    });
  }

  test.skipIf(noTabToLinks)("a control that holds Tab is found", async () => {
    await planted(
      <button
        type="button"
        onKeyDown={(event) => {
          if (event.key === "Tab") event.preventDefault();
        }}
      >
        trap
      </button>,
      "",
    );
    expect(await walk()).toContain(
      'Tab went to button "trap", not button "after the page"',
    );
  });

  test.skipIf(noTabToLinks)("a control with no ring is found", async () => {
    await planted(
      <button type="button" className="plant-bare">
        bare
      </button>,
      ".plant-bare:focus-visible { outline: none !important }",
    );
    expect(await walk()).toEqual(['no focus ring: button "bare"']);
  });

  test.skipIf(noTabToLinks)(
    "a control drawn at no opacity is found",
    async () => {
      await planted(
        <div className="plant-faded">
          <button type="button">faded</button>
        </div>,
        ".plant-faded { opacity: 0 }",
      );
      expect(await walk()).toEqual(['not drawn: button "faded"']);
    },
  );

  test.skipIf(noTabToLinks)(
    "a ring cut off by its container is found",
    async () => {
      await planted(
        <div className="plant-tight">
          <button type="button">tight</button>
        </div>,
        ".plant-tight { overflow: hidden; inline-size: max-content }",
      );
      expect(await walk()).toEqual(['ring clipped: button "tight"']);
    },
  );

  test.skipIf(noTabToLinks)("a control under a bar is found", async () => {
    await planted(
      <>
        <a href="#/rules">under</a>
        <div className="plant-bar">bar</div>
      </>,
      ".plant-bar { position: fixed; inset: auto 0 0; block-size: 100dvh }",
    );
    expect(await walk()).toContain('covered: a "under" by div "bar"');
  });

  test("an animation and a transition are found", async () => {
    await planted(
      <p className="plant-moving">spin</p>,
      `@keyframes plant-spin { to { rotate: 1turn } }
      .plant-moving { animation: plant-spin 1s infinite; transition: color 1s }`,
    );
    expect(moving()).toEqual(
      expect.arrayContaining(['moves: p "spin"', "running: CSSAnimation"]),
    );
  });
});
