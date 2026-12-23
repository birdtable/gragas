// What a change costs the element's two list views, in rows React rendered
// (react.performance.1): the number conformance/render-budgets.json allows the
// same list on the page. And the one search handler the element's pages keep
// across moves reads the newest address and the newest listener.
import { rowsRendered } from "../../core/test/rows-rendered.ts";
import { answers } from "@gragas/contract/fixtures/answers";
import { keys, type RowsDocumentValue } from "../../core/data/index.ts";
import { rowsOf } from "../../core/test/rows.ts";
import { createMessages, type Loaded } from "@gragas/core";
import { QueryClient } from "@tanstack/react-query";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import * as z from "zod";
import budgetsText from "../../../conformance/render-budgets.json?raw";
import { define, navigateEvent } from "../src/index.ts";

const say = createMessages("en");
const base = `${location.origin}/redrawn/`;
const worker = setupWorker(answers(`${base}*`, { status: 404 }));
let drawn: HTMLElement | undefined;

beforeAll(async () => {
  await worker.start({
    onUnhandledFrame: "error",
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterAll(() => {
  worker.stop();
});
afterEach(() => {
  drawn?.remove();
  worker.resetHandlers();
});

const BudgetsSchema = z.object({
  lists: z.array(z.object({ view: z.string(), rendered: z.number() })),
});
const budgets = BudgetsSchema.parse(JSON.parse(budgetsText));

function budget(view: string): number {
  const found = budgets.lists.find((b) => b.view === view);
  if (found === undefined) throw new Error(`${view} has no budget`);
  return found.rendered;
}

const frame = (): Promise<number> =>
  new Promise((done) => requestAnimationFrame(done));

async function settled(): Promise<void> {
  for (let i = 0; i < 4; i += 1) await frame();
}

const shadow = (): ShadowRoot => {
  const root = drawn?.shadowRoot;
  if (!root) throw new Error("the element has no open shadow root");
  return root;
};

async function shown(
  view: "rules" | "tools",
  attributes: Readonly<Record<string, string>> = { view },
): Promise<HTMLElement> {
  define();
  worker.use(answers(`${base}rows.json`, () => ({ document: rowsOf() })));
  const element = document.createElement("gragas-explorer");
  drawn = element;
  element.setAttribute("src", `${base}bundle.json`);
  for (const [name, value] of Object.entries(attributes))
    element.setAttribute(name, value);
  document.body.append(element);
  const at =
    view === "rules" ? '[data-part="rules-view"]' : `[data-view="${view}"]`;
  await expect
    .poll(() => shadow().querySelector<HTMLElement>(at)?.dataset["state"], {
      timeout: 10_000,
    })
    .toBe("ready");
  await settled();
  return element;
}

/** The element's own query cache, found above any node it drew. */
function cache(): QueryClient {
  const node = shadow().querySelector("table");
  if (node === null) throw new Error("no table drawn");
  const key = Object.keys(node).find((k) => k.startsWith("__reactFiber$"));
  let fiber: unknown = key === undefined ? null : Reflect.get(node, key);
  while (typeof fiber === "object" && fiber !== null) {
    const props: unknown = Reflect.get(fiber, "memoizedProps");
    if (typeof props === "object" && props !== null) {
      const client: unknown = Reflect.get(props, "client");
      if (client instanceof QueryClient) return client;
    }
    fiber = Reflect.get(fiber, "return");
  }
  throw new Error("no query client above the table");
}

const SAID = "changed under the reader";

async function update(
  change: (page: RowsDocumentValue) => void,
): Promise<number> {
  const client = cache();
  const held = client.getQueryData<Loaded<RowsDocumentValue>>(keys.rows());
  if (held === undefined) throw new Error("the cache holds no rows");
  const next = structuredClone(held);
  change(next.value);
  return rowsRendered(async () => {
    client.setQueryData(keys.rows(), next);
    await expect.poll(() => shadow().textContent).toContain(SAID);
    await settled();
  });
}

const changes = {
  rules: ({ rows }: RowsDocumentValue) => {
    const id = rows.rules[0]?.id;
    const prose = rows["rule-prose"].find((p) => p.id === id);
    if (prose === undefined) throw new Error("the first rule has no prose");
    prose.statement = SAID;
  },
  tools: ({ rows }: RowsDocumentValue) => {
    const binding = rows["rule-bindings"].find((b) => b.rung > 0);
    if (binding === undefined) throw new Error("no binding above rung 0");
    binding.value = JSON.stringify(SAID);
  },
} as const;

describe.each(["rules", "tools"] as const)("the element's %s list", (view) => {
  test("renders one row for a change to one row", async () => {
    await shown(view);
    expect(await update(changes[view])).toBe(budget(view));
  });
});

const openers = (): HTMLElement[] => [
  ...shadow().querySelectorAll<HTMLElement>("[data-open]"),
];

async function clickOpen(button: HTMLElement): Promise<void> {
  button.click();
  await expect.poll(() => button.getAttribute("aria-expanded")).toBe("true");
  await settled();
}

test("opening a tool renders the one row whose button changes", async () => {
  await shown("tools");
  const [first] = openers();
  if (first === undefined) throw new Error("no tool to open");
  expect(openers().length).toBeGreaterThan(1);
  expect(await rowsRendered(() => clickOpen(first))).toBe(budget("tools"));
});

// The second row's button is drawn once and kept, so it holds the handler the
// page was given at its first draw.
test("a kept row moves from the newest address, to the newest listener", async () => {
  const element = await shown("tools", {
    location: "/tools?utm_source=first",
  });
  const [one, two] = openers();
  if (one === undefined || two === undefined)
    throw new Error("fewer than two tools");
  const seen: string[] = [];
  const listener =
    (name: string) =>
    (event: Event): void => {
      const detail: unknown = Reflect.get(event, "detail");
      const to: unknown = Reflect.get(Object(detail), "location");
      seen.push(`${name} ${String(to)}`);
    };
  const before = listener("old");
  element.addEventListener(navigateEvent, before);
  element.setAttribute("location", "/tools?utm_source=second");
  await settled();
  await clickOpen(one);
  element.removeEventListener(navigateEvent, before);
  element.addEventListener(navigateEvent, listener("new"));
  await clickOpen(two);
  const at = (name: string, tool: HTMLElement): string =>
    `${name} /tools?open=${String(tool.dataset["open"])}&utm_source=second`;
  // A move made on top of the last one keeps what that one set.
  const byKind = [...shadow().querySelectorAll("button")].find(
    (b) => b.textContent === say("tools.group.kind"),
  );
  if (byKind === undefined) throw new Error("no grouping by kind");
  byKind.click();
  await settled();
  expect(seen).toEqual([
    at("old", one),
    at("new", two),
    `new /tools?group=kind&open=${String(two.dataset["open"])}&utm_source=second`,
  ]);
});
