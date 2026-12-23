// A live update to a list the reader is looking at: the page's rows change in
// the query cache under a drawn view. Scroll, focus, an open detail and typed
// text stay where they are (web.states.12), and the update costs what
// conformance/render-budgets.json allows the list, in commits, in rows React
// rendered and in rows whose DOM changed (react.performance.1). The same file
// names every live list, and test/web-rules.test.ts fails a list it does not
// name.
import { rowsRendered } from "../../core/test/rows-rendered.ts";
import { keys, type RowsDocumentValue } from "../../core/data/index.ts";
import { createExplorerClient, type Loaded } from "@gragas/core";
import { page, userEvent } from "vitest/browser";
import { afterEach, describe, expect, test } from "vitest";
import * as z from "zod";
import budgetsText from "../../../conformance/render-budgets.json?raw";
import { addresses, close, draw } from "./open-view.tsx";

const BudgetsSchema = z.object({
  lists: z.array(
    z.object({
      view: z.string(),
      commits: z.number(),
      rows: z.number(),
      rendered: z.number(),
    }),
  ),
});
const budgets = BudgetsSchema.parse(JSON.parse(budgetsText));

afterEach(() => {
  close();
});

type Change = (page: RowsDocumentValue) => void;

const SAID = "changed under the reader";

/** One row of the list changes: a rule's statement, or an entry's value. */
const changes: Readonly<Record<"rules" | "tools", Change>> = {
  rules: ({ rows }) => {
    const id = rows.rules[0]?.id;
    const prose = rows["rule-prose"].find((p) => p.id === id);
    if (prose === undefined) throw new Error("the first rule has no prose");
    prose.statement = SAID;
  },
  tools: ({ rows }) => {
    const binding = rows["rule-bindings"].find((b) => b.rung > 0);
    if (binding === undefined) throw new Error("no binding above rung 0");
    binding.value = JSON.stringify(SAID);
  },
};

interface Drawn {
  /** Commits of the app since the view was ready. */
  readonly commits: () => number;
  readonly update: (change: Change) => Promise<void>;
}

/** The app's commits, as the profiler counts them. */
let committed = 0;

async function shown(view: "rules" | "tools"): Promise<Drawn> {
  const client = createExplorerClient();
  committed = 0;
  draw(addresses[view], {
    client,
    onCommit: () => {
      committed += 1;
    },
  });
  const drawn =
    view === "rules" ? '[data-part="rules-view"]' : `[data-view="${view}"]`;
  await expect
    .poll(() => document.querySelector<HTMLElement>(drawn)?.dataset["state"], {
      timeout: 10_000,
    })
    .toBe("ready");
  await settled();
  committed = 0;
  return {
    commits: () => committed,
    update: async (change) => {
      const held = client.getQueryData<Loaded<RowsDocumentValue>>(keys.rows());
      if (held === undefined) throw new Error("the cache holds no rows");
      const next = structuredClone(held);
      change(next.value);
      client.setQueryData(keys.rows(), next);
      await expect.poll(() => document.body.textContent).toContain(SAID);
      await settled();
    },
  };
}

const frame = (): Promise<number> =>
  new Promise((done) => requestAnimationFrame(done));

/** Waits until two frames pass with no commit. */
async function settled(): Promise<void> {
  let before = -1;
  while (before !== committed) {
    before = committed;
    await frame();
    await frame();
  }
}

/** The list's rows that were written to, added or taken away while `act` ran. */
async function rowsDrawn(act: () => Promise<void>): Promise<number> {
  const touched = new Set<Node>();
  const rowOf = (node: Node): Element | null | undefined =>
    (node instanceof Element ? node : node.parentElement)?.closest("tr");
  const seen = new MutationObserver((records) => {
    for (const record of records) {
      const own = rowOf(record.target);
      if (own) touched.add(own);
      for (const node of [...record.addedNodes, ...record.removedNodes]) {
        if (node instanceof HTMLTableRowElement) touched.add(node);
      }
    }
  });
  seen.observe(document.body, {
    subtree: true,
    childList: true,
    characterData: true,
    attributes: true,
  });
  try {
    await act();
  } finally {
    seen.disconnect();
  }
  return touched.size;
}

/** What a list's update cost over its budget. */
function over(
  view: string,
  cost: Readonly<{ commits: number; rows: number; rendered: number }>,
): string[] {
  const budget = budgets.lists.find((b) => b.view === view);
  if (budget === undefined) return [`${view} has no budget`];
  return (["commits", "rows", "rendered"] as const)
    .filter((unit) => cost[unit] > budget[unit])
    .map(
      (unit) =>
        `${view}: ${String(cost[unit])} ${unit}, over ${String(budget[unit])}`,
    );
}

interface Looked {
  readonly scroll: number;
  readonly focus: Element | null;
  readonly open: readonly boolean[];
  readonly typed: readonly string[];
}

const looking = (): Looked => ({
  scroll: window.scrollY,
  focus: document.activeElement,
  open: [...document.querySelectorAll("details")].map((d) => d.open),
  typed: [...document.querySelectorAll("input")].map((i) => i.value),
});

/** What moved between two looks. */
const moved = (before: Looked, after: Looked): string[] =>
  (["scroll", "focus", "open", "typed"] as const).filter((what) =>
    what === "open" || what === "typed"
      ? JSON.stringify(before[what]) !== JSON.stringify(after[what])
      : before[what] !== after[what],
  );

/** The reader at work: typing in the rules' search, or in an opened fold. */
const readers = {
  rules: async () => {
    const search = page.getByRole("searchbox");
    await userEvent.fill(search, "e");
    await settled();
    window.scrollTo(0, 200);
  },
  tools: async () => {
    const summary = document.querySelector<HTMLElement>("details > summary");
    if (summary === null) throw new Error("the fixture draws no fold");
    await userEvent.click(summary);
    summary.focus();
    summary.scrollIntoView({ block: "center" });
    await settled();
  },
} as const;

const lists = ["rules", "tools"] as const;

test("every budgeted list is one this file updates", () => {
  expect(budgets.lists.map((b) => b.view).sort()).toEqual([...lists]);
});

describe.each(lists)("an update to the %s list", (view) => {
  test("moves nothing the reader is looking at", async () => {
    await page.viewport(1000, 400);
    const drawn = await shown(view);
    await readers[view]();
    const before = looking();
    expect(before.scroll).toBeGreaterThan(0);
    await drawn.update(changes[view]);
    expect(moved(before, looking())).toEqual([]);
  });

  test("costs no more than its budget", async () => {
    const drawn = await shown(view);
    let rows = 0;
    const rendered = await rowsRendered(async () => {
      rows = await rowsDrawn(() => drawn.update(changes[view]));
    });
    const commits = drawn.commits();
    expect(rows).toBeGreaterThan(0);
    expect(rendered).toBeGreaterThan(0);
    expect(commits).toBeGreaterThan(0);
    expect(over(view, { commits, rows, rendered })).toEqual([]);
  });
});

describe("the plants", () => {
  test("a view drawn anew under the reader has moved them", async () => {
    await page.viewport(1000, 400);
    await shown("tools");
    await readers.tools();
    const before = looking();
    close();
    await shown("tools");
    expect(moved(before, looking())).toEqual(
      expect.arrayContaining(["focus", "open"]),
    );
  });

  test("an update that draws every row again is over budget", async () => {
    const drawn = await shown("rules");
    const rows = await rowsDrawn(() =>
      drawn.update((value) => {
        for (const prose of value.rows["rule-prose"]) prose.statement = SAID;
      }),
    );
    const cost = { commits: drawn.commits(), rows, rendered: 0 };
    expect(over("rules", cost)).toContainEqual(
      expect.stringContaining("rows, over 1"),
    );
  });

  test("a list rendered twice for one change is over budget", async () => {
    const drawn = await shown("rules");
    const rendered = await rowsRendered(async () => {
      await drawn.update(changes.rules);
      await drawn.update(({ rows }) => {
        const prose = rows["rule-prose"][1];
        if (prose === undefined) throw new Error("no second rule");
        prose.statement = SAID;
      });
    });
    expect(over("rules", { commits: 0, rows: 0, rendered })).toEqual([
      expect.stringContaining("rendered, over"),
    ]);
  });
});
