// The filter sheet in a real browser: which of the button and the controls
// shows at each side of the compact token, and the sheet against a fake host
// of each shape the port allows (push and Back, push alone, neither, no host).
// Back, Close or Escape never leaves the page, and the last filters stay.
import { useLayoutEffect, useState, type ReactElement } from "react";
import { page, userEvent } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { say } from "../say.ts";
import { FilterSheet } from "./filter-sheet.tsx";
import { restored, useSheet } from "./sheet.ts";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});
afterAll(async () => {
  await page.viewport(414, 896);
});

// The trigger and the inline controls are children of the part's root; the
// sheet is the part itself, drawn in a portal.
const region = (name: string): HTMLElement | null =>
  document.querySelector<HTMLElement>(
    `[data-part='filter-sheet'] > [data-region='${name}'], [data-part='filter-sheet'][data-region='${name}']`,
  );
const showing = (name: string): boolean => {
  const el = region(name);
  return el !== null && getComputedStyle(el).display !== "none";
};

async function press(name: string): Promise<void> {
  const button = [...document.querySelectorAll("button")].find(
    (b) => b.textContent === name,
  );
  expect(button === undefined ? `no ${name} button` : "found").toBe("found");
  button?.focus();
  await userEvent.keyboard("{Enter}");
  await shown?.settled();
}

async function drawn(
  width: number,
  open: boolean,
  onClose = (): void => undefined,
): Promise<void> {
  await page.viewport(width, 800);
  shown = render(
    <FilterSheet
      open={open}
      count={2}
      onOpen={() => undefined}
      onClose={onClose}
    >
      <button type="button" className="gr-button gr-target">
        enforced
      </button>
    </FilterSheet>,
  );
  await shown.settled();
}

test("below the compact token the button shows; from it up, the controls", async () => {
  await drawn(390, false);
  expect([showing("trigger"), showing("inline")]).toEqual([true, false]);
  expect(region("trigger")?.textContent).toBe(
    say("part.filters.set", { count: "2" }),
  );
  shown?.unmount();
  await drawn(900, false);
  expect([showing("trigger"), showing("inline")]).toEqual([false, true]);
});

test("Escape asks to close", async () => {
  let closed = 0;
  await drawn(390, true, () => {
    closed += 1;
  });
  expect(region("sheet")).not.toBeNull();
  await userEvent.keyboard("{Escape}");
  await expect.poll(() => closed).toBe(1);
});

test("restored puts the sheet's last filters back, and nothing when they hold", () => {
  expect(restored({ part: "go", sheet: "filters" }, {})).toEqual({
    part: "go",
  });
  expect(restored({ part: "go", sheet: "filters" }, { part: "go" })).toBe(
    undefined,
  );
  expect(restored(undefined, {})).toBe(undefined);
  expect(restored({ sheet: "filters" }, { sheet: "filters" })).toBe(undefined);
});

// The fake host: a list of addresses and where Back stands in it.
type Search = Readonly<{ part?: string; sheet?: "filters" }>;
type Shape = Readonly<{ host: boolean; push: boolean; back: boolean }>;
type History = Readonly<{ entries: readonly Search[]; at: number }>;

let now: History = { entries: [], at: 0 };
let left = false;
let goBack: () => void = () => undefined;

function Host({
  shape,
  first,
}: Readonly<{ shape: Shape; first: Search }>): ReactElement {
  const [h, setH] = useState<History>({ entries: [first], at: 0 });
  const search = h.entries[h.at] ?? {};
  const onSearch = (next: Search, how?: "push"): void => {
    setH((c) =>
      how === "push" && shape.push
        ? { entries: [...c.entries.slice(0, c.at + 1), next], at: c.at + 1 }
        : {
            entries: c.entries.map((e, i) => (i === c.at ? next : e)),
            at: c.at,
          },
    );
  };
  const onBack = (): void => {
    setH((c) => {
      if (c.at === 0) left = true;
      return { ...c, at: Math.max(0, c.at - 1) };
    });
  };
  // The test reads the history and presses Back from outside: hand both out
  // after each render, never during it.
  useLayoutEffect(() => {
    now = h;
    goBack = onBack;
  });
  const sheet = useSheet(search, {
    onSearch: shape.host ? onSearch : undefined,
    onBack: shape.back ? onBack : undefined,
  });
  return (
    <FilterSheet
      open={sheet.open}
      count={search.part === undefined ? 0 : 1}
      onOpen={sheet.onOpen}
      onClose={sheet.onClose}
    >
      <button
        type="button"
        onClick={() => {
          onSearch({ ...search, part: "go" });
        }}
      >
        go
      </button>
    </FilterSheet>
  );
}

const current = (): Search | undefined => now.entries[now.at];

describe("the sheet against each host", () => {
  afterEach(() => {
    left = false;
  });

  const shapes = [
    [
      "push and Back, closed by Close",
      { host: true, push: true, back: true },
      2,
    ],
    [
      "push and Back, closed by Back",
      { host: true, push: true, back: true },
      2,
    ],
    ["push with no Back", { host: true, push: true, back: false }, 2],
    ["no push and no Back", { host: true, push: false, back: false }, 1],
  ] as const;
  for (const [name, shape, entries] of shapes) {
    test(`${name}: closes in place and keeps the filter`, async () => {
      await page.viewport(390, 800);
      shown = render(<Host shape={shape} first={{}} />);
      await shown.settled();
      await press(say("part.filters"));
      expect(current()).toEqual({ sheet: "filters" });
      expect(region("sheet")).not.toBeNull();
      await press("go");
      expect(current()).toEqual({ sheet: "filters", part: "go" });
      if (name.endsWith("by Back")) goBack();
      else await press(say("part.close"));
      await expect.poll(current).toEqual({ part: "go" });
      await expect.poll(() => region("sheet")).toBeNull();
      expect([now.entries.length, left]).toEqual([entries, false]);
    });
  }

  test("a sheet the page did not open closes by a replace, not by Back", async () => {
    await page.viewport(390, 800);
    const shape = { host: true, push: true, back: true };
    shown = render(
      <Host shape={shape} first={{ part: "go", sheet: "filters" }} />,
    );
    await shown.settled();
    expect(region("sheet")).not.toBeNull();
    await press(say("part.close"));
    await expect.poll(current).toEqual({ part: "go" });
    expect([now.entries.length, left]).toEqual([1, false]);
  });

  test("with no host the sheet is the page's own state", async () => {
    await page.viewport(390, 800);
    const shape = { host: false, push: false, back: false };
    shown = render(<Host shape={shape} first={{}} />);
    await shown.settled();
    await press(say("part.filters"));
    expect(region("sheet")).not.toBeNull();
    await press(say("part.close"));
    await expect.poll(() => region("sheet")).toBeNull();
    expect([now.entries, left]).toEqual([[{}], false]);
  });
});
