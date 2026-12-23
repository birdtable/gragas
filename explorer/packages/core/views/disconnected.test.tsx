// Disconnected is never a blank page (web.states.11): every view says it is
// disconnected, and when it last tried, in a status region.
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { render, type Rendered } from "../test/render.tsx";
import { viewStories } from "../test/view-stories.ts";
import * as here from "../../standalone/src/here/here.stories.tsx";
import { createFormatter } from "../formatter/index.ts";

const views: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  ...viewStories,
  here,
};

const at = Date.UTC(2026, 2, 3, 14, 5);

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null;
const isComponent = (
  value: unknown,
): value is (props: Record<string, unknown>) => ReactElement =>
  typeof value === "function";

/** The view with its Error story's args, handed the disconnected state. */
function disconnected(module: Readonly<Record<string, unknown>>): ReactElement {
  const meta = module["default"];
  const component = isRecord(meta) ? meta["component"] : undefined;
  const error = module["Error"];
  const args = isRecord(error) ? error["args"] : undefined;
  if (!isComponent(component) || !isRecord(args)) {
    throw new Error("no Error story");
  }
  const prop = ["region", "state"].find((key) => key in args);
  if (prop === undefined) throw new Error("no prop holds the state");
  const file = "rows.json";
  return createElement(component, {
    ...args,
    [prop]: { state: "disconnected", file, at, retry: true },
  });
}

/** What the page lacks: the word, the time, both inside a status region. */
function faults(): string[] {
  const said = [...document.querySelectorAll('[role="status"]')]
    .map((region) => region.textContent)
    .join(" ");
  const time = createFormatter().dateTime(at);
  return [
    ...(said.includes("Disconnected") ? [] : ["no status says disconnected"]),
    ...(said.includes(time) ? [] : ["no status says when"]),
  ];
}

/** What each status region held when it came onto the page. */
function regions(): Readonly<{ arrived: () => readonly string[] }> {
  // By element: a region is seen with each added node that holds it.
  const held = new Map<Element, string>();
  const note = (records: readonly MutationRecord[]): void => {
    for (const node of records.flatMap((r) => [...r.addedNodes])) {
      if (!(node instanceof Element)) continue;
      const found = [...node.querySelectorAll('[role="status"]')];
      if (node.matches('[role="status"]')) found.push(node);
      for (const region of found) {
        if (!held.has(region)) held.set(region, region.textContent);
      }
    }
  };
  const observer = new MutationObserver(note);
  observer.observe(document.body, { childList: true, subtree: true });
  return {
    arrived: () => {
      note(observer.takeRecords());
      observer.disconnect();
      return [...held.values()];
    },
  };
}

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

describe("disconnected (web.states.11)", () => {
  test.each(Object.entries(views))(
    "%s says it is disconnected, and since when",
    async (_, module) => {
      const watch = regions();
      shown = render(disconnected(module));
      await shown.settled();
      await expect.poll(faults).toEqual([]);
      expect(watch.arrived()).toEqual([""]);
    },
  );

  test("fails its plant: the region and its words mounted at once", async () => {
    const watch = regions();
    shown = render(<p role="status">Disconnected</p>);
    await shown.settled();
    expect(watch.arrived()).not.toEqual([""]);
  });

  test.each([
    ["a blank page", <main key="blank" />],
    [
      "no time",
      <p key="time" role="status">
        Disconnected
      </p>,
    ],
    [
      "no status region",
      <p key="status">Disconnected 3 Mar 2026, 14:05 UTC</p>,
    ],
  ])("fails its plant: %s", async (_, plant) => {
    shown = render(plant);
    await shown.settled();
    expect(faults()).not.toEqual([]);
  });
});
