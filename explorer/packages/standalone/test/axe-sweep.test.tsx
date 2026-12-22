// The accessibility sweep: the standalone app's twelve views by
// their addresses, in both themes, at 1440 and 390 px, each through the
// accessibility engine with the whole page's rules on. What it finds is held
// against explorer/accessibility-known.yaml, which only shrinks. The stories
// cover each view's other states (core/views/stories.test.tsx).
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { RouterProvider } from "@tanstack/react-router";
import { load } from "js-yaml";
import type { ReactElement } from "react";
import { flushSync } from "react-dom";
import { createRoot, type Root } from "react-dom/client";
import { page } from "vitest/browser";
import { afterAll, afterEach, describe, expect, test } from "vitest";
import * as z from "zod";
import knownText from "../../../accessibility-known.yaml?raw";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import reportText from "../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import { findings } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { createAppRouter, type AppRouter } from "../src/router.tsx";
import { viewIds } from "../src/views.ts";

const views = [...viewIds, "here"] as const;
type View = (typeof views)[number];

/** Each view at one address that draws it: a view with none does not compile. */
const addresses = {
  rules: "#/rules",
  rule: "#/rules/go.errors.1",
  relations: "#/relations/rule/go.errors.1",
  rulebooks: "#/rulebooks",
  tools: "#/tools",
  coverage: "#/coverage",
  standing: "#/standing",
  health: "#/health",
  changelog: "#/changelog",
  terms: "#/terms",
  attention: "#/attention",
  here: "#/here",
} as const satisfies Record<View, string>;
const widths = [1440, 390] as const;

/** The rows the list may hold: a fix lowers it with its row, nothing raises it. */
const most = 8;

const RowSchema = z.strictObject({
  view: z.string(),
  theme: z.enum(themes),
  width: z.literal(widths),
  rule: z.string(),
  owner: z.string().min(1),
  // A public number, or the words explorer/rules.yaml uses for a private one.
  ticket: z.string().regex(/^(#\d+|on the private tracker)$/),
  end: z.date(),
});
type Row = z.infer<typeof RowSchema>;
const ListSchema = z.strictObject({ rows: z.array(RowSchema) });

/** The list's rows: one without an owner, a ticket or an end is refused. */
const listed = (text: string): Row[] => ListSchema.parse(load(text)).rows;

type Found = Pick<Row, "view" | "theme" | "width" | "rule">;
const key = (f: Found): string =>
  `${f.view} ${f.theme} ${String(f.width)}: ${f.rule}`;

/** The rows whose end has passed: each excuses nothing any more. */
const expired = (rows: readonly Row[], now: Date): string[] =>
  rows
    .filter((r) => r.end.getTime() + 86_400_000 <= now.getTime())
    .map((r) => `ended: ${key(r)}`);

/** What one page's findings and the list disagree on. */
function against(
  rows: readonly Row[],
  at: Omit<Found, "rule">,
  found: readonly string[],
): string[] {
  const here = rows.filter(
    (r) => r.view === at.view && r.theme === at.theme && r.width === at.width,
  );
  return [
    ...found
      .filter((rule) => !here.some((r) => r.rule === rule))
      .map((rule) => `new: ${key({ ...at, rule })}`),
    ...here
      .filter((r) => !found.includes(r.rule))
      .map((r) => `gone, remove its row: ${key(r)}`),
  ];
}

const rows = listed(knownText);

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

/** The view drawn, its data read. */
async function open(view: View): Promise<void> {
  inline("bundle.json", bundleText);
  inline("report.json", reportText);
  window.location.hash = addresses[view];
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  router = createAppRouter({ client: createExplorerClient(), source });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(<RouterProvider router={router} />);
  const drawn =
    view === "rules" ? '[data-part="rules-view"]' : `[data-view="${view}"]`;
  await expect
    .poll(() => document.querySelector<HTMLElement>(drawn)?.dataset["state"])
    .toBe("ready");
}

function close(): void {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  for (const b of blocks.splice(0)) b.remove();
  root = undefined;
  router = undefined;
  host = undefined;
  window.location.hash = "";
}

afterEach(() => {
  close();
  delete document.documentElement.dataset["theme"];
});
afterAll(async () => {
  await page.viewport(414, 896);
});

describe("the sweep", () => {
  test("covers the eleven views and the here view", () => {
    expect(views).toHaveLength(12);
  });

  test("the known list names only its pages, and does not grow", () => {
    expect(rows.filter((r) => !(r.view in addresses))).toEqual([]);
    expect(rows).toHaveLength(most);
  });

  test("no row of the known list has passed its end", () => {
    expect(expired(rows, new Date())).toEqual([]);
  });

  for (const view of views) {
    for (const theme of themes) {
      for (const width of widths) {
        test(`${view} in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          document.documentElement.dataset["theme"] = theme;
          await open(view);
          // The shell has not put the theme back to its own.
          expect(document.documentElement.dataset["theme"]).toBe(theme);
          const found = await findings("page");
          expect(against(rows, { view, theme, width }, found)).toEqual([]);
        });
      }
    }
  }
});

describe("plants", () => {
  const row =
    '{ view: rules, theme: dark, width: 390, rule: label, owner: o, ticket: "#1", end: 2027-01-31 }';
  const at = { view: "rules", theme: "dark", width: 390 } as const;

  let added: Root | undefined;
  let sheet: HTMLStyleElement | undefined;
  afterEach(() => {
    added?.unmount();
    added = undefined;
    sheet?.remove();
    sheet = undefined;
  });

  async function planted(plant: ReactElement): Promise<string[]> {
    await open("rules");
    sheet = document.createElement("style");
    sheet.textContent = `.plant-faint { color: #999; background: #aaa }
      .plant-gradient { color: #777; background: linear-gradient(#000, #fff) }`;
    document.head.append(sheet);
    const at = document.createElement("div");
    document.querySelector("main")?.append(at);
    added = createRoot(at);
    flushSync(() => {
      added?.render(plant);
    });
    return findings("page");
  }

  test.each([
    {
      name: "a missing label",
      plant: <input type="text" />,
      rule: "label",
    },
    {
      name: "a low-contrast pair",
      plant: <p className="plant-faint">faint words</p>,
      rule: "color-contrast",
    },
    {
      name: "a contrast the engine cannot measure",
      plant: <p className="plant-gradient">words over a gradient</p>,
      rule: "color-contrast (incomplete)",
    },
    {
      name: "a nested control",
      plant: (
        <div role="button" tabIndex={0}>
          <a href="#/rules">inside</a>
        </div>
      ),
      rule: "nested-interactive",
    },
  ])("$name is found", async ({ plant, rule }) => {
    expect(against([], at, await planted(plant))).toEqual([
      `new: rules dark 390: ${rule}`,
    ]);
  });

  test.each(["owner", "ticket", "end"])(
    "a row with no %s is refused",
    (field) => {
      const without = row.replace(new RegExp(`, ${field}: [^,}]+`), "");
      expect(without).not.toBe(row);
      expect(() => listed(`rows: [${without}]`)).toThrow(field);
    },
  );

  test("a row is refused from the day after its end", () => {
    const ending = listed(`rows: [${row}]`);
    expect(expired(ending, new Date("2027-01-31T23:00:00Z"))).toEqual([]);
    expect(expired(ending, new Date("2027-02-01T00:00:00Z"))).toEqual([
      "ended: rules dark 390: label",
    ]);
  });

  test("a row that matches nothing is refused", () => {
    expect(against(listed(`rows: [${row}]`), at, [])).toEqual([
      "gone, remove its row: rules dark 390: label",
    ]);
  });
});
