// A change is announced (web.accessibility.10). A screen reader reads out what
// changes inside a live region it already knows, so the words of a change must
// arrive in a region that was on the page before them: a refresh that failed,
// and a filtered view's new count.
import { createElement, useEffect, useState, type ReactElement } from "react";
import { afterEach, describe, expect, test, vi } from "vitest";
import { render, type Rendered } from "../test/render.tsx";
import * as here from "../../standalone/src/here/here.stories.tsx";
import { viewStories } from "../test/view-stories.ts";
import * as rules from "./rules/rules-view.stories.tsx";
import * as standing from "./standing/standing.stories.tsx";
import * as tools from "./tools/tools.stories.tsx";

const views: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  ...viewStories,
  here,
};

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null;
const isComponent = (
  value: unknown,
): value is (props: Record<string, unknown>) => ReactElement =>
  typeof value === "function";

function drawn(
  module: Readonly<Record<string, unknown>>,
  story: string,
): ReactElement {
  const meta = module["default"];
  const component = isRecord(meta) ? meta["component"] : undefined;
  const named = module[story];
  const args = isRecord(named) ? named["args"] : undefined;
  if (!isComponent(component) || !isRecord(args)) {
    throw new Error(`no ${story} story`);
  }
  return createElement(component, args);
}

const live = '[aria-live], [role="status"], [role="alert"]';
const regions = (): Element[] => [...document.querySelectorAll(live)];

/** Whether one of the regions that were on the page before now holds `at`. */
const announced = (before: readonly Element[], at: Element): boolean =>
  before.some((region) => region.isConnected && region.contains(at));

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

describe("a refresh that failed is announced", () => {
  for (const [view, module] of Object.entries(views)) {
    test(`on the ${view} view`, async () => {
      shown = render(drawn(module, "Default"));
      await shown.settled();
      const before = regions();
      shown.rerender(drawn(module, "Stale"));
      await shown.settled();
      const notice = document.querySelector('[data-part="banner"]');
      if (notice === null) throw new Error("the stale story draws no notice");
      expect(announced(before, notice)).toBe(true);
    });
  }

  test("plant: a region that arrives with its words is not one known before", async () => {
    shown = render(<div />);
    const before = regions();
    shown.rerender(
      <div>
        <p role="status">words</p>
      </div>,
    );
    await shown.settled();
    const at = document.querySelector('[role="status"]');
    expect(at !== null && announced(before, at)).toBe(false);
  });
});

// One change, one announcement: a region inside another is read out twice.
describe("no live region lies in another", () => {
  const nested = (): string[] =>
    regions()
      .filter((region) => region.parentElement?.closest(live) != null)
      .map((region) => region.outerHTML.slice(0, 120));

  for (const [view, module] of Object.entries(views)) {
    test(`on the ${view} view, in every story`, async () => {
      for (const story of Object.keys(module)) {
        if (story === "default") continue;
        shown = render(drawn(module, story));
        await shown.settled();
        expect(nested()).toEqual([]);
        shown.unmount();
        shown = undefined;
      }
    });
  }

  test("plant: a status in a polite region is found", async () => {
    shown = render(
      <div aria-live="polite">
        <p role="status">words</p>
      </div>,
    );
    await shown.settled();
    expect(nested()).toEqual(['<p role="status">words</p>']);
  });
});

describe("a filtered view's new count is announced", () => {
  test("on the rules view", async () => {
    shown = render(drawn(rules, "Default"));
    await shown.settled();
    const before = regions();
    shown.rerender(drawn(rules, "Filtered"));
    await shown.settled();
    const count = document.querySelector('[data-part="rules-count"]');
    expect(count !== null && announced(before, count)).toBe(true);
  });

  test("on the standing view", async () => {
    const story = standing.Default.args;
    const { state } = story;
    if (state.state !== "ready")
      throw new Error("the default story is not ready");
    const { chain } = state.value;
    shown = render(<standing.default.component {...story} />);
    await shown.settled();
    const before = regions();
    shown.rerender(
      <standing.default.component
        {...story}
        state={{
          ...state,
          value: {
            ...state.value,
            chain: { ...chain, total: chain.total - 1 },
          },
        }}
      />,
    );
    await shown.settled();
    const count = document.querySelector(
      '[data-region="chain"] [data-part="count"]',
    );
    expect(count?.getAttribute("data-value")).toBe(String(chain.total - 1));
    expect(count !== null && announced(before, count)).toBe(true);
  });

  test("on the tools view", async () => {
    shown = render(drawn(tools, "Default"));
    await shown.settled();
    const matching = document.querySelector('[data-region="matching"]');
    expect(matching !== null && announced(regions(), matching)).toBe(true);
  });
});

// web.accessibility.10, a notice stays: nothing takes one off the page on a
// clock, so it goes when it is dismissed or its cause ends.
describe("a notice stays", () => {
  const stillThere = async (ui: ReactElement): Promise<boolean> => {
    // The clock is faked before the drawing, so a timer set while it is drawn
    // is one the test runs out.
    vi.useFakeTimers({ toFake: ["setTimeout", "setInterval"] });
    try {
      shown = render(ui);
      await vi.advanceTimersByTimeAsync(60 * 60 * 1000);
      vi.useRealTimers();
      await shown.settled();
      return document.querySelector('[data-part="banner"]') !== null;
    } finally {
      vi.useRealTimers();
    }
  };

  test("after a long while", async () => {
    expect(await stillThere(drawn(tools, "Stale"))).toBe(true);
  });

  test("plant: a notice that takes itself off is found", async () => {
    function Fleeting(): ReactElement | null {
      const [there, setThere] = useState(true);
      useEffect(() => {
        const timer = setTimeout(() => {
          setThere(false);
        }, 5000);
        return () => {
          clearTimeout(timer);
        };
      }, []);
      return there ? <div data-part="banner">words</div> : null;
    }
    expect(await stillThere(<Fleeting />)).toBe(false);
  });
});
