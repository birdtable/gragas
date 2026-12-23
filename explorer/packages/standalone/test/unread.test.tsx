// A value nobody read is a dash with its reason, never a blank, 0, idle or
// clean (web.states.5): every route of the app is drawn over a page whose rules
// have nothing bound to them and whose numbers were never read. The routes are
// the router's own, so a new view is covered without a line here.
// Holds part of react.cycle.5: the same drawing counts the documents each route reads
// on a first load, held to the budget below.
import { fixtureDocuments, rowsOf } from "../../core/test/rows.ts";
import {
  documentBlocks,
  type DataSource,
  type RowsDocumentValue,
} from "@gragas/core";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import { say } from "../src/say.ts";
import { render } from "../../core/test/render.tsx";
import { mount, routes, unmount } from "./app.tsx";

/** The tables that say what was read about a rule, none of it read here. */
const read = [
  "rule-tools",
  "rule-owners",
  "rule-bindings",
  "rule-decisions",
  "rule-sources",
  "rule-reviews",
  "rule-trials",
  "rule-settled",
] as const;

function unread(): RowsDocumentValue {
  const page = rowsOf();
  return {
    ...page,
    rows: {
      ...page.rows,
      ...Object.fromEntries(read.map((table) => [table, []])),
    },
    documents: {
      ...page.documents,
      proof: [],
      health: page.documents.health.map((number) => ({
        ...number,
        value: null,
      })),
    },
  };
}

/** What a drawn page says of a value in a way the rule refuses. */
function faults(main: ParentNode): string[] {
  const said = (node: Element): string => node.textContent.trim();
  const blank = [...main.querySelectorAll("td, dd")]
    .filter((slot) => said(slot) === "" && slot.querySelector("svg") === null)
    .map((slot) => `a blank slot: ${slot.outerHTML}`);
  const unexplained = [...main.querySelectorAll('[data-part="dash"]')]
    .filter((dash) => (dash.getAttribute("title") ?? "") === "")
    .map(() => "a dash with no reason");
  const filled = [...main.querySelectorAll('[data-part="health-tile"]')]
    .map((tile) => tile.querySelector('[data-part="tile-value"]') ?? tile)
    .filter((value) => value.querySelector('[data-part="dash"]') === null)
    .map((value) => `a number nobody read, drawn as ${said(value)}`);
  const calm = [...main.querySelectorAll("td, dd")]
    .filter((slot) => /^(idle|clean)$/i.test(said(slot)))
    .map((slot) => `a value drawn as ${said(slot)}`);
  return [...blank, ...unexplained, ...filled, ...calm];
}

const blocks: HTMLScriptElement[] = [];

beforeAll(() => {
  const files = [
    ...fixtureDocuments(unread()),
    { file: "report.json", text: reportText },
  ];
  for (const { file, text } of files) {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text;
    document.head.append(block);
    blocks.push(block);
  }
});
afterAll(() => {
  for (const block of blocks.splice(0)) block.remove();
});
afterEach(() => {
  unmount();
});

/** A source that notes each document asked of it, inline or over the network. */
function source(asked: string[] = []): DataSource {
  const blocks = documentBlocks(document);
  return {
    base: "http://127.0.0.1:9/",
    inline: {
      read: (file) => {
        asked.push(file);
        return blocks.read(file);
      },
    },
  };
}

/** How many documents each route may read on a first load (react.cycle.5). */
const budget: Readonly<Record<string, number>> = {
  "/": 2,
  "/attention": 2,
  "/changelog": 2,
  "/coverage": 2,
  "/health": 2,
  "/here": 2,
  "/relations/$kind/$id": 2,
  "/rulebooks": 2,
  "/rules": 2,
  "/rules/$id": 2,
  "/standing": 2,
  "/terms": 2,
  "/tools": 2,
};

const views = Object.keys(routes(source())).map((path): [string, string] => [
  path,
  path.replace("$kind", "rule").replace("$id", "go.errors.1"),
]);

/** Why a route's reads are not the ones its budget allows. */
function overspent(path: string, asked: readonly string[]): string[] {
  const allowed = budget[path];
  if (allowed === undefined) return [`${path} has no read budget`];
  return asked.length === allowed
    ? []
    : [`${path} read ${asked.join(", ")}: budget ${String(allowed)}`];
}

/** A view is drawn once it has its heading and nothing in it still loads. */
const drawn = (): boolean =>
  document.querySelector("main h1") !== null &&
  document.querySelector("main [data-view='error']") === null &&
  document.querySelector("main [data-state='loading']") === null &&
  document.querySelector("main")?.textContent.includes(say("shell.loading")) ===
    false;

describe("a value nobody read (web.states.5)", () => {
  test("there are views to draw, and numbers nobody read", () => {
    expect(views.length).toBeGreaterThan(10);
    expect(unread().documents.health.length).toBeGreaterThan(0);
  });

  test.each(views)("is never filled on %s", async (path, at) => {
    const asked: string[] = [];
    mount({ source: source(asked), at });
    await expect.poll(drawn).toBe(true);
    const main = document.querySelector("main");
    expect(main === null ? ["no main"] : faults(main)).toEqual([]);
    expect(overspent(path, asked)).toEqual([]);
  });

  test("the budget names the router's routes and no other (react.cycle.5)", () => {
    expect(Object.keys(budget).sort()).toEqual(
      views.map(([path]) => path).sort(),
    );
  });

  test("fails its plant: one read more, and a route with no budget", () => {
    const allowed = budget["/rules"] ?? 0;
    const more = Array.from({ length: allowed + 1 }, () => "rows.json");
    expect(overspent("/rules", more)).toHaveLength(1);
    expect(overspent("/new", [])).toEqual(["/new has no read budget"]);
  });

  test("the health view draws a dash for each number nobody read", async () => {
    mount({ source: source(), at: "/health" });
    await expect
      .poll(
        () =>
          document.querySelectorAll(
            '[data-part="health-tile"] [data-part="dash"]',
          ).length,
      )
      .toBeGreaterThanOrEqual(unread().documents.health.length);
  });

  test("fails its plant: a blank, a bare dash, a zero and a clean", () => {
    const plant = render(
      <>
        <dl>
          <dd />
          <dd>
            <span data-part="dash" title="">
              -
            </span>
          </dd>
          <dd>clean</dd>
        </dl>
        <div data-part="health-tile">
          <span data-part="tile-value">0</span>
        </div>
      </>,
    );
    const found = faults(plant.container);
    plant.unmount();
    expect(found).toHaveLength(4);
  });
});
