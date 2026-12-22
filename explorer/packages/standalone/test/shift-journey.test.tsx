// Layout shift through the shell, in a real browser, both engines
// (web.layout.3, web.layout.1): each view's address opened in a viewport of
// 390, 900 and 1440 pixels in both themes, with the fixture bundle and report
// inlined. Every box a reader can see at first paint (not one clipped away) is
// measured again once the view is ready, and none has moved more than 8
// pixels. Where the engine reports layout shifts (the Layout Instability API,
// which Chromium has and WebKit does not), their sum, the cumulative layout
// shift, is at most 0.1. At 320 and 390 the page never scrolls sideways.
import { fixtureDocuments } from "../../core/test/rows.ts";
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { RouterProvider } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import * as z from "zod";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import { createAppRouter, type AppRouter } from "../src/router.tsx";

let root: Root | undefined;
let router: AppRouter | undefined;
let host: HTMLElement | undefined;
const blocks: HTMLScriptElement[] = [];

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

function open(hash: string): void {
  for (const { file, text } of fixtureDocuments()) inline(file, text);
  inline("report.json", reportText);
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  router = createAppRouter({ client: createExplorerClient(), source });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(<RouterProvider router={router} />);
}

function close(): void {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  for (const b of blocks.splice(0)) b.remove();
  root = undefined;
  router = undefined;
  host = undefined;
}

afterEach(() => {
  close();
  window.location.hash = "";
  delete document.documentElement.dataset["theme"];
});
afterAll(async () => {
  await page.viewport(414, 896);
});

// The eleven views, each at an address the fixture holds.
const addresses = [
  "#/rules",
  "#/rules/go.errors.1",
  "#/relations/rule/go.errors.1",
  "#/rulebooks",
  "#/tools",
  "#/coverage",
  "#/standing",
  "#/health",
  "#/changelog",
  "#/terms",
  "#/attention",
] as const;

const frame = (): Promise<void> =>
  new Promise((resolve) => {
    requestAnimationFrame(() => {
      resolve();
    });
  });

const region = (): HTMLElement | null =>
  document.querySelector<HTMLElement>(
    'main [data-view][data-state], main [data-part="rules-view"][data-state]',
  );
const settledState = (): string | undefined => {
  const state = region()?.dataset["state"];
  return state === "loading" ? undefined : state;
};

type Box = Readonly<{ el: Element; x: number; y: number }>;

/** Whether a computed `clip-path` cuts the whole box away: an inset whose opposite sides meet or cross. */
function clipsAll(clipPath: string): boolean {
  const inset = /^inset\((.*?)(?:\s+round\b.*)?\)$/.exec(clipPath.trim());
  if (inset?.[1] === undefined) return false;
  const sides = inset[1].trim().split(/\s+/);
  const pct = sides.map((s) => (s.endsWith("%") ? Number.parseFloat(s) : NaN));
  const [top = NaN, right = top, bottom = top, left = right] = pct;
  return top + bottom >= 100 || left + right >= 100;
}

/** Whether `el` is drawn nowhere: it, or an ancestor, is clipped away (the visually-hidden pattern), so a reader never sees it move. */
function drawnNowhere(el: Element): boolean {
  for (let at: Element | null = el; at !== null; at = at.parentElement) {
    if (clipsAll(getComputedStyle(at).clipPath)) return true;
  }
  return false;
}

/** Every element the page draws with a box, as it stands now: not the ones drawn nowhere. */
function boxes(scope: ParentNode = document): Box[] {
  return [...scope.querySelectorAll("main *, header *, nav *")].flatMap(
    (el) => {
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) return [];
      return drawnNowhere(el) ? [] : [{ el, x: r.x, y: r.y }];
    },
  );
}

/** The boxes that were drawn at `before` and have moved more than `limit` pixels since. */
export function moved(before: readonly Box[], limit: number): string[] {
  return before.flatMap(({ el, x, y }) => {
    if (!el.isConnected) return [];
    const r = el.getBoundingClientRect();
    const by = Math.max(Math.abs(r.x - x), Math.abs(r.y - y));
    if (by <= limit) return [];
    const name =
      el instanceof HTMLElement && el.dataset["part"] !== undefined
        ? el.dataset["part"]
        : el.tagName.toLowerCase();
    return [`${name} moved ${String(Math.round(by))} px`];
  });
}

const ShiftSchema = z.object({
  value: z.number(),
  hadRecentInput: z.boolean(),
});
const shifts =
  typeof PerformanceObserver !== "undefined" &&
  PerformanceObserver.supportedEntryTypes.includes("layout-shift");

/** Opens `hash` and returns what moved after first paint and the layout shift the engine summed, if it reports one. */
async function measure(
  hash: string,
): Promise<{ moved: string[]; cls: number | null }> {
  let cls = 0;
  const observer = shifts
    ? new PerformanceObserver((list) => {
        for (const entry of list.getEntries()) {
          const shift = ShiftSchema.parse(entry);
          if (!shift.hadRecentInput) cls += shift.value;
        }
      })
    : null;
  observer?.observe({ type: "layout-shift" });
  open(hash);
  await frame();
  const first = boxes();
  await expect.poll(settledState).toBeDefined();
  await frame();
  await frame();
  if (observer !== null) {
    for (const entry of observer.takeRecords()) {
      const shift = ShiftSchema.parse(entry);
      if (!shift.hadRecentInput) cls += shift.value;
    }
    observer.disconnect();
  }
  return { moved: moved(first, 8), cls: observer === null ? null : cls };
}

describe("the moved check", () => {
  test("fails a box pushed down by a late block, and passes a box left alone", async () => {
    const still = document.createElement("p");
    still.textContent = "still";
    const pushed = document.createElement("p");
    pushed.textContent = "pushed";
    // No margins: the two p margins collapse into one, and a block put between
    // them splits it, which would add a margin to the push.
    for (const p of [still, pushed]) p.style.margin = "0";
    document.body.append(still, pushed);
    try {
      const before = [still, pushed].map((el) => {
        const r = el.getBoundingClientRect();
        return { el, x: r.x, y: r.y };
      });
      expect(moved(before, 8)).toEqual([]);
      const late = document.createElement("div");
      late.style.height = "40px";
      pushed.before(late);
      expect(moved(before, 8)).toEqual(["p moved 40 px"]);
      late.remove();
    } finally {
      still.remove();
      pushed.remove();
    }
  });
});

describe("the boxes the journey measures", () => {
  test("ignores a hidden header cell that moves, and reports a visible cell that moves", () => {
    const main = document.createElement("main");
    const table = document.createElement("table");
    table.style.borderCollapse = "collapse";
    const thead = table.createTHead();
    thead.style.cssText =
      "position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)";
    const th = document.createElement("th");
    th.textContent = "Strength";
    thead.insertRow().append(th);
    const td = document.createElement("td");
    td.textContent = "cell";
    table.createTBody().insertRow().append(td);
    main.append(table);
    document.body.append(main);
    try {
      const before = boxes(main);
      expect(before.map((b) => b.el)).toContain(td);
      expect(before.map((b) => b.el)).not.toContain(th);
      th.style.position = "relative";
      th.style.left = "40px";
      expect(moved(before, 8)).toEqual([]);
      td.style.position = "relative";
      td.style.left = "40px";
      expect(moved(before, 8)).toEqual(["td moved 40 px"]);
    } finally {
      main.remove();
    }
  });
});

for (const width of [390, 900, 1440]) {
  for (const theme of ["light", "dark"] as const) {
    describe(`at ${String(width)} pixels in ${theme}`, () => {
      for (const hash of addresses) {
        test(`${hash} moves nothing after first paint`, async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          const { moved: found, cls } = await measure(hash);
          expect(found).toEqual([]);
          // An engine that reports no layout shift sums none.
          expect(cls ?? 0).toBeLessThanOrEqual(0.1);
        });
      }
    });
  }
}

for (const width of [320, 390]) {
  describe(`at ${String(width)} pixels`, () => {
    for (const hash of addresses) {
      test(`${hash} never scrolls the page sideways`, async () => {
        await page.viewport(width, 800);
        open(hash);
        await expect.poll(settledState).toBeDefined();
        expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(width);
      });
    }
  });
}
