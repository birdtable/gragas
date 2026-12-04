// The faults the old site review found, as journeys in a real browser, both
// engines: keys typed after the palette closes reach the page; one Escape
// closes exactly one overlay; a row opens at once on its press; no table
// column is cut at 390 pixels. Each check has a plant here that does the old
// fault and fails it, so each journey is shown red against a deliberate break.
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { CommandPalette, Dialog } from "@gragas/core/parts";
import { RouterProvider } from "@tanstack/react-router";
import { useEffect, useState, type ReactElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { page, userEvent } from "vitest/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import { createAppRouter, type AppRouter } from "../src/router.tsx";

let root: Root | undefined;
let router: AppRouter | undefined;
let host: HTMLElement | undefined;
let sheet: HTMLStyleElement | undefined;
const blocks: HTMLScriptElement[] = [];

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

function mount(element: ReactElement): void {
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(element);
}

function open(hash: string): void {
  inline("bundle.json", bundleText);
  inline("report.json", reportText);
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  router = createAppRouter({ client: createExplorerClient(), source });
  mount(<RouterProvider router={router} />);
}

function style(text: string): void {
  sheet = document.createElement("style");
  sheet.textContent = text;
  document.head.append(sheet);
}

afterEach(() => {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  sheet?.remove();
  for (const b of blocks.splice(0)) b.remove();
  root = undefined;
  router = undefined;
  host = undefined;
  sheet = undefined;
  window.location.hash = "";
});
afterAll(async () => {
  await page.viewport(414, 896);
});

/** The keys the page itself hears while `type` runs: a key held back by anything above the page never reaches it. */
async function keysThePageHears(type: () => Promise<void>): Promise<string> {
  let heard = "";
  const listen = (event: KeyboardEvent): void => {
    if (!event.defaultPrevented) heard += event.key;
  };
  document.addEventListener("keydown", listen);
  try {
    await type();
  } finally {
    document.removeEventListener("keydown", listen);
  }
  return heard;
}

/** How many overlays are open: a dialog's popup or a plant's. */
const overlays = (): number =>
  document.querySelectorAll("[data-region='popup'], [data-plant='overlay']")
    .length;

/** How long from a press to the part it opens being in the page, in milliseconds; Infinity past a second. */
async function delayOf(
  selector: string,
  press: () => Promise<void>,
): Promise<number> {
  let pressed: number | undefined;
  let shown: number | undefined;
  const onPress = (): void => {
    pressed ??= performance.now();
  };
  const watch = new MutationObserver(() => {
    if (shown === undefined && document.querySelector(selector) !== null) {
      shown = performance.now();
    }
  });
  document.addEventListener("click", onPress, true);
  watch.observe(document.body, { childList: true, subtree: true });
  try {
    await press();
    const start = performance.now();
    while (shown === undefined && performance.now() - start < 1000) {
      await new Promise((resolve) => {
        setTimeout(resolve, 10);
      });
    }
  } finally {
    document.removeEventListener("click", onPress, true);
    watch.disconnect();
  }
  return pressed === undefined || shown === undefined
    ? Infinity
    : shown - pressed;
}

/** The longest a press may wait for what it opens: the limit of a response felt as instant. */
const INSTANT_MS = 100;

/**
 * The quickest of three presses, each closed before the next. A busy runner
 * can stall any one press; a press that waits on purpose waits every time.
 */
async function quickestOf(
  selector: string,
  press: () => Promise<void>,
  close: () => Promise<void>,
): Promise<number> {
  const delays: number[] = [];
  for (let round = 0; round < 3; round += 1) {
    delays.push(await delayOf(selector, press));
    await close();
    await expect.poll(() => document.querySelector(selector)).toBeNull();
  }
  return Math.min(...delays);
}

/**
 * Whether the element is drawn nowhere: it, or a box around it that clips what
 * it holds, is a pixel or less. The stacked table's visually hidden header is
 * one such box: its cells keep their full size inside a 1 px clipped head.
 */
function drawnNowhere(element: HTMLElement): boolean {
  for (
    let at: HTMLElement | null = element;
    at !== null;
    at = at.parentElement
  ) {
    const box = at.getBoundingClientRect();
    if (box.width > 1 && box.height > 1) continue;
    if (at === element) return true;
    const shown = getComputedStyle(at);
    if (shown.overflow !== "visible" || shown.clipPath !== "none") return true;
  }
  return false;
}

/** The drawn cells of every table whose text is cut: clipped inside the cell or past the viewport's edge. */
function cutCells(): { checked: number; cut: string[] } {
  const cut: string[] = [];
  let checked = 0;
  for (const cell of document.querySelectorAll<HTMLElement>(
    "table :is(td, th)",
  )) {
    if (drawnNowhere(cell)) continue;
    const box = cell.getBoundingClientRect();
    checked += 1;
    const clipped = cell.scrollWidth > cell.clientWidth + 1;
    const past = box.right > window.innerWidth + 1 || box.left < -1;
    if (clipped || past) {
      cut.push(
        `${cell.textContent.slice(0, 24)}: ${String(Math.round(box.left))} to ${String(Math.round(box.right))}`,
      );
    }
  }
  return { checked, cut };
}

describe("keys after the palette closes", () => {
  // The palette has no exit animation, yet Base UI waits a frame before it
  // unmounts, and WebKit can hold that frame past the poll: close at once.
  beforeAll(() => {
    Reflect.set(globalThis, "BASE_UI_ANIMATIONS_DISABLED", true);
  });
  afterAll(() => {
    Reflect.deleteProperty(globalThis, "BASE_UI_ANIMATIONS_DISABLED");
  });

  test("reach the page", async () => {
    let ran = "";
    mount(
      <CommandPalette
        trigger="Commands"
        commands={[{ id: "rules", label: "Open the rules" }]}
        onRun={(id) => {
          ran = id;
        }}
      />,
    );
    await page.getByRole("button", { name: "Commands" }).click();
    await expect.poll(overlays).toBe(1);
    // The dialog moves focus to its input a frame after it opens; WebKit's
    // click leaves focus on the page, so a key typed sooner lands there.
    await expect
      .element(page.getByRole("searchbox", { name: "Command palette" }))
      .toHaveFocus();
    await userEvent.keyboard("rules{Enter}");
    await expect.poll(() => ran).toBe("rules");
    await expect.poll(overlays).toBe(0);
    const heard = await keysThePageHears(() => userEvent.keyboard("abc"));
    expect(heard).toBe("abc");
  });

  test("plant: a closed palette that still takes the keys fails the check", async () => {
    function Swallows(): ReactElement {
      useEffect(() => {
        // The old fault: the closed palette's listener still holds the keys.
        const hold = (event: KeyboardEvent): void => {
          event.preventDefault();
        };
        window.addEventListener("keydown", hold, true);
        return () => {
          window.removeEventListener("keydown", hold, true);
        };
      }, []);
      return <p>closed</p>;
    }
    mount(<Swallows />);
    await expect.poll(() => document.body.textContent).toContain("closed");
    const heard = await keysThePageHears(() => userEvent.keyboard("abc"));
    expect(heard).toBe("");
  });
});

describe("one Escape", () => {
  test("closes exactly one overlay, the one on top", async () => {
    mount(
      <Dialog trigger="Details" title="Details">
        <CommandPalette
          trigger="Commands"
          commands={[]}
          onRun={(id) => {
            throw new Error(`nothing runs here, ${id} ran`);
          }}
        />
      </Dialog>,
    );
    await page.getByRole("button", { name: "Details" }).click();
    await expect.poll(overlays).toBe(1);
    await page.getByRole("button", { name: "Commands" }).click();
    await expect.poll(overlays).toBe(2);
    await userEvent.keyboard("{Escape}");
    await expect.poll(overlays).toBe(1);
    // The one left is the dialog, not the palette.
    expect(
      document.querySelector("[data-part='dialog'][data-region='popup']"),
    ).not.toBeNull();
    await userEvent.keyboard("{Escape}");
    await expect.poll(overlays).toBe(0);
  });

  test("plant: two overlays that each close on any Escape fail the check", async () => {
    function Leaky({ name }: { readonly name: string }): ReactElement | null {
      const [shown, setShown] = useState(true);
      useEffect(() => {
        // The old fault: every overlay listens on the document for Escape.
        const close = (event: KeyboardEvent): void => {
          if (event.key === "Escape") setShown(false);
        };
        document.addEventListener("keydown", close);
        return () => {
          document.removeEventListener("keydown", close);
        };
      }, []);
      return shown ? <div data-plant="overlay">{name}</div> : null;
    }
    mount(
      <>
        <Leaky name="under" />
        <Leaky name="over" />
      </>,
    );
    await expect.poll(overlays).toBe(2);
    await userEvent.keyboard("{Escape}");
    await expect.poll(overlays).toBe(0);
    // Two closed on one Escape: the check above wants one.
    expect(overlays()).not.toBe(1);
  });
});

describe("a row", () => {
  test("opens at once on its press: the tool's panel", async () => {
    open("#/tools");
    const opener = page.getByRole("button", { name: /^Open / }).first();
    await expect.element(opener).toBeInTheDocument();
    const delay = await quickestOf(
      "[data-part='side-panel']",
      () => opener.click(),
      () => page.getByRole("button", { name: "Close panel" }).click(),
    );
    expect(delay).toBeLessThanOrEqual(INSTANT_MS);
  });

  test("plant: a row that waits before it opens fails the check", async () => {
    function Waits(): ReactElement {
      const [shown, setShown] = useState(false);
      return (
        <>
          <button
            type="button"
            onClick={() => {
              // The old fault: the press waits out a delay before opening.
              setTimeout(() => {
                setShown(true);
              }, 300);
            }}
          >
            Open late
          </button>
          {shown ? (
            <aside data-part="side-panel">
              <button
                type="button"
                onClick={() => {
                  setShown(false);
                }}
              >
                Close panel
              </button>
            </aside>
          ) : null}
        </>
      );
    }
    mount(<Waits />);
    const delay = await quickestOf(
      "[data-part='side-panel']",
      () => page.getByRole("button", { name: "Open late" }).click(),
      () => page.getByRole("button", { name: "Close panel" }).click(),
    );
    expect(delay).toBeGreaterThan(INSTANT_MS);
  });
});

describe("at 390 pixels", () => {
  for (const view of ["rules", "tools"] as const) {
    test(`no column of the ${view} view is cut`, async () => {
      await page.viewport(390, 900);
      open(`#/${view}`);
      await expect
        .poll(() => document.querySelector("main table"))
        .not.toBeNull();
      const { checked, cut } = cutCells();
      expect(checked).toBeGreaterThan(0);
      expect(cut).toEqual([]);
    });
  }

  test("plant: a cell that clips its text fails the check", async () => {
    await page.viewport(390, 900);
    // A fixed layout holds the column to its width (a cell's max-width binds
    // nothing in an auto table), and the table sits well inside the viewport,
    // so the one cut is the clipped cell, not the page's margin.
    style(
      ".plant-cut { width: 300px; table-layout: fixed } .plant-cut td:first-child { width: 80px; overflow: hidden; white-space: nowrap }",
    );
    mount(
      <table className="plant-cut">
        <tbody>
          <tr>
            <td>errors.wrap-with-context-and-a-long-tail</td>
            <td>3</td>
          </tr>
        </tbody>
      </table>,
    );
    // The root renders on its own schedule: measure once the cells are in.
    await expect
      .poll(() => document.querySelectorAll(".plant-cut td").length)
      .toBe(2);
    const { checked, cut } = cutCells();
    expect(checked).toBe(2);
    expect(cut).toHaveLength(1);
  });
});
