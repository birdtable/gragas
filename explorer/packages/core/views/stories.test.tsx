// The views' stories through the harness: every story of every view passes the
// accessibility engine in both themes, and every Error story offers a Retry
// that asks for the data again, exactly once a press (web.states.4). A count
// of calls to the story's `onRetry` is the request counter here; the data
// layer's own test holds that a retry is a new request (data.test.ts).
import axe from "axe-core";
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { render, themes, words, type Rendered } from "../test/render.tsx";
import * as attention from "./attention/attention.stories.tsx";
import * as changelog from "./changelog/changelog.stories.tsx";
import * as coverage from "./coverage/coverage.stories.tsx";
import * as health from "./health/health.stories.tsx";
import * as relations from "./relations/relations.stories.tsx";
import * as rulebooks from "./rulebooks/rulebooks.stories.tsx";
import * as rules from "./rules/rules-view.stories.tsx";
import * as standing from "./standing/standing.stories.tsx";
import * as terms from "./terms/terms.stories.tsx";
import * as tools from "./tools/tools.stories.tsx";

type Component = (props: Record<string, unknown>) => ReactElement;

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null;
const isComponent = (value: unknown): value is Component =>
  typeof value === "function";

const modules: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  attention,
  changelog,
  coverage,
  health,
  relations,
  rulebooks,
  rules,
  standing,
  terms,
  tools,
};

/** A view's component and its stories' args, by story name. */
function read(module: Readonly<Record<string, unknown>>): {
  component: Component;
  stories: Map<string, Record<string, unknown>>;
} {
  const meta = module["default"];
  const component = isRecord(meta) ? meta["component"] : undefined;
  if (!isComponent(component)) {
    throw new Error("a view's stories name no component");
  }
  const stories = new Map<string, Record<string, unknown>>();
  for (const [name, story] of Object.entries(module)) {
    if (name === "default") continue;
    const args = isRecord(story) ? story["args"] : undefined;
    if (!isRecord(args)) throw new Error(`${name} is no story: it has no args`);
    stories.set(name, args);
  }
  return { component, stories };
}

async function violations(): Promise<string[]> {
  // The library's focus guards (WebKit gives them a button role and no name)
  // are its own inert edge elements, not a view's markup.
  const results = await axe.run(
    { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
    {
      rules: {
        // A view's body is a region of a page, not a page.
        region: { enabled: false },
        "landmark-one-main": { enabled: false },
        "page-has-heading-one": { enabled: false },
      },
    },
  );
  return results.violations.map((v) => v.id);
}

/** The page's Retry buttons, by their words. */
const retries = (): HTMLButtonElement[] =>
  [...document.querySelectorAll<HTMLButtonElement>("button")].filter(
    (b) => b.textContent.trim() === words["part.retry"],
  );

/** How many times one press of the page's one Retry asks for the data. */
function requestsOnRetry(ui: (onRetry: () => void) => ReactElement): {
  buttons: number;
  requests: number;
} {
  let requests = 0;
  shown = render(
    ui(() => {
      requests += 1;
    }),
  );
  const buttons = retries();
  buttons[0]?.click();
  return { buttons: buttons.length, requests };
}

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

describe("the views' stories", () => {
  test("are the ten views', each with an Error story", () => {
    expect(Object.keys(modules)).toHaveLength(10);
    for (const [view, module] of Object.entries(modules)) {
      expect([view, read(module).stories.has("Error")]).toEqual([view, true]);
    }
  });
});

for (const [view, module] of Object.entries(modules)) {
  const { component, stories } = read(module);
  describe(`${view}`, () => {
    for (const [name, args] of stories) {
      for (const theme of themes) {
        test(`${name} in ${theme} passes the accessibility engine`, async () => {
          shown = render(createElement(component, args), { theme });
          await shown.settled();
          expect(document.body.textContent.length).toBeGreaterThan(0);
          expect(await violations()).toEqual([]);
        });
      }
    }

    test("Error offers a Retry that asks for the data again, once a press", () => {
      const args = stories.get("Error") ?? {};
      const got = requestsOnRetry((onRetry) =>
        createElement(component, { ...args, onRetry }),
      );
      expect(got).toEqual({ buttons: 1, requests: 1 });
    });
  });
}

describe("plants", () => {
  test("a Retry that asks for nothing fails the Retry check", () => {
    const got = requestsOnRetry(() => (
      <p>
        The rules could not be read.{" "}
        <button type="button">{words["part.retry"]}</button>
      </p>
    ));
    expect(got).toEqual({ buttons: 1, requests: 0 });
  });

  test("an error with no Retry fails the Retry check", () => {
    const got = requestsOnRetry(() => <p>The rules could not be read.</p>);
    expect(got).toEqual({ buttons: 0, requests: 0 });
  });

  test("a button with no name fails the accessibility engine", async () => {
    shown = render(
      <p>
        <button type="button" />
      </p>,
    );
    await shown.settled();
    expect(await violations()).toContain("button-name");
  });
});
