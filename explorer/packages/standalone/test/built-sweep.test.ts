// The accessibility sweep of the built outputs: the standalone page from a
// file, the iframe entry's page and the element's one file on a plain page,
// each view in both themes at 1440 and 390 px. The sweeps from source are
// axe-sweep.test.tsx, the element's and the plugins'; this one holds that what
// is built says the same. A violation fails, and so does a result the engine
// could not decide unless it is listed below, and no page is wider than its
// window.
import { readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import { createRequire } from "node:module";
import type { AddressInfo } from "node:net";
import { basename, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { chromium, webkit, type BrowserType, type Page } from "playwright";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import * as z from "zod";
import { engines, type Engine } from "../../../test/engines.ts";
import { addresses, type View } from "../../core/test/addresses.ts";
import { rowsOf } from "../../core/test/rows.ts";
import { buildPage, tags } from "./page-checks.ts";

// The engine of the accessibility rules, from the package that depends on it.
const axeSource = readFileSync(
  createRequire(
    fileURLToPath(new URL("../../core/package.json", import.meta.url)),
  ).resolve("axe-core/axe.min.js"),
  "utf8",
);

/** What the engine leaves undecided and why that stands: one view's rule, on
 * the elements `only` names and no other. It only shrinks. */
const undecided = [
  {
    view: "relations",
    rule: "color-contrast",
    only: ".gr-relations-svg text",
    reason:
      "the engine finds no ground under a drawing's text; axe-sweep.test.tsx measures the pair from source",
  },
] as const;

const elementDir = fileURLToPath(new URL("../../element/", import.meta.url));
const embedConfig = fileURLToPath(
  new URL("../vite.embed.config.ts", import.meta.url),
);
const report = readFileSync(
  fileURLToPath(
    new URL(
      "../../../../internal/host/assets/contract/fixture/report-weakened.json",
      import.meta.url,
    ),
  ),
  "utf8",
);
const rows = JSON.stringify(rowsOf());

/** A block's text, as the program writes it: nothing can close the tag early. */
const safe = (json: string): string => json.replaceAll("<", "\\u003c");

/** The page with these documents written into its empty data blocks. */
function filled(html: string, docs: Readonly<Record<string, string>>): string {
  let page = html;
  for (const block of tags(html, "script")) {
    const file = block.attrs["data-file"];
    const text = file === undefined ? undefined : docs[file];
    if (file === undefined || text === undefined) continue;
    page = page.replace(
      `<script type="application/json" data-file="${file}"></script>`,
      () =>
        `<script type="application/json" data-file="${file}">${safe(text)}</script>`,
    );
  }
  return page;
}

const hostPage = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>A host page</title></head><body>
<script type="module" src="gragas-element.js"></script>
<gragas-explorer src="./"></gragas-explorer></body></html>`;

const types: Readonly<Record<string, string>> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".woff2": "font/woff2",
};

/** Serves the named files of a folder, and these texts, on 127.0.0.1. */
async function serve(
  dir: string,
  held: Readonly<Record<string, string>>,
): Promise<{ origin: string; server: Server }> {
  const server = createServer((req, res) => {
    const path = new URL(req.url ?? "/", "http://x").pathname.slice(1);
    let body: string | Buffer | undefined = held[path];
    if (body === undefined) {
      try {
        // By base name or under assets/ alone: nothing climbs out of the folder.
        const name = basename(path);
        body = readFileSync(
          path.startsWith("assets/")
            ? join(dir, "assets", name)
            : join(dir, name),
        );
      } catch {
        res.writeHead(404).end();
        return;
      }
    }
    const extension = path.slice(path.lastIndexOf("."));
    res.writeHead(200, {
      "content-type": types[extension] ?? "application/octet-stream",
    });
    res.end(body);
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const address: string | AddressInfo | null = server.address();
  if (address === null || typeof address === "string") {
    throw new Error("no port");
  }
  return { origin: `http://127.0.0.1:${String(address.port)}`, server };
}

/** One built output: its views, where its page is, and how one is drawn. */
interface Packaging {
  readonly name: "standalone" | "iframe" | "element";
  readonly views: readonly View[];
  readonly url: () => string;
  readonly draw: (page: Page, view: View) => Promise<void>;
  readonly theme: (page: Page, theme: Theme) => Promise<void>;
  /** The rules of a whole page are the host's on a page that is not ours. */
  readonly page: boolean;
}

type Theme = "light" | "dark";

const isView = (name: string): name is View => name in addresses;
const all = Object.keys(addresses).filter(isView);
// The iframe and the element hold no here view.
const elsewhere = all.filter((view) => view !== "here");

async function shows(page: Page, view: View): Promise<void> {
  await page.waitForSelector(
    view === "rules"
      ? '[data-part="rules-view"][data-state="ready"]'
      : `[data-view="${view}"][data-state="ready"]`,
    { timeout: 20_000 },
  );
}

/** The app's pages: a view by its address, the theme on the root. */
const byAddress = {
  draw: async (page: Page, view: View): Promise<void> => {
    await page.evaluate((hash) => {
      location.hash = hash;
    }, addresses[view]);
    await shows(page, view);
  },
  theme: async (page: Page, theme: Theme): Promise<void> => {
    await page.evaluate((name) => {
      document.documentElement.dataset["theme"] = name;
    }, theme);
  },
};

let standaloneUrl = "";
let iframeUrl = "";
let elementUrl = "";
const servers: Server[] = [];
const folders: string[] = [];

const packagings: readonly Packaging[] = [
  {
    name: "standalone",
    views: all,
    url: () => standaloneUrl,
    page: true,
    ...byAddress,
  },
  {
    name: "iframe",
    views: elsewhere,
    url: () => iframeUrl,
    page: true,
    ...byAddress,
  },
  {
    name: "element",
    views: elsewhere,
    url: () => elementUrl,
    page: false,
    draw: async (page, view) => {
      const rule = addresses.rule.slice("#/rules/".length);
      await page.evaluate(
        ([name, id]) => {
          const element = document.querySelector("gragas-explorer");
          element?.setAttribute("rule", id);
          element?.setAttribute("view", name);
        },
        [view, rule] as const,
      );
      await shows(page, view);
    },
    // The element paints no ground: a host that asks for a theme draws its
    // page in it.
    theme: async (page, theme) => {
      await page.evaluate((name) => {
        document.documentElement.style.colorScheme = name;
        document.body.style.background = "Canvas";
        document.body.style.color = "CanvasText";
        const element = document.querySelector<HTMLElement>("gragas-explorer");
        element?.setAttribute("data-theme", name);
        element?.style.setProperty("--gr-text-ink", "CanvasText", "important");
      }, theme);
    },
  },
];

beforeAll(async () => {
  const standalone = await buildPage();
  folders.push(standalone);
  const index = join(standalone, "index.html");
  writeFileSync(
    index,
    filled(readFileSync(index, "utf8"), {
      "rows.json": rows,
      "report.json": report,
    }),
  );
  standaloneUrl = pathToFileURL(index).href;

  const embed = await buildPage(embedConfig);
  folders.push(embed);
  const iframe = await serve(embed, { "rows.json": rows });
  iframeUrl = `${iframe.origin}/index.html?embed=1`;

  const folder = await buildPage(
    join(elementDir, "vite.folder.config.ts"),
    elementDir,
  );
  folders.push(folder);
  const element = await serve(folder, {
    "host.html": hostPage,
    "rows.json": rows,
  });
  elementUrl = `${element.origin}/host.html`;
  servers.push(iframe.server, element.server);
}, 300_000);

afterAll(async () => {
  await Promise.all(
    servers.map((s) => new Promise<void>((done) => s.close(() => done()))),
  );
  for (const folder of folders)
    rmSync(folder, { recursive: true, force: true });
});

const FoundSchema = z.object({
  id: z.string(),
  nodes: z.array(z.object({ at: z.string(), why: z.string() })),
});
const ResultsSchema = z.object({
  violations: z.array(FoundSchema),
  incomplete: z.array(FoundSchema),
  listed: z.array(z.string()),
});

/** One rule's line: its id, then the first three elements by axe's target
 * (`>>` crosses into a shadow root), each with the message keys its checks
 * gave, or their ids where they gave none, and how many elements more. */
function said({ id, nodes }: z.infer<typeof FoundSchema>, note = ""): string {
  const first = nodes.slice(0, 3).map((n) => `${n.at} [${n.why}]`);
  const more =
    nodes.length > first.length
      ? ` and ${String(nodes.length - first.length)} more`
      : "";
  return `${id}${note}: ${first.join(", ")}${more}`;
}

/** The rules the drawn page breaks, and those left undecided: an undecided
 * rule whose every element the list names is left out, and named in
 * `listed`. */
async function sweep(
  page: Page,
  view: View,
  whole: boolean,
): Promise<z.infer<typeof ResultsSchema>> {
  await page.evaluate(axeSource);
  const excused = undecided.filter((u) => u.view === view);
  const off = whole
    ? []
    : ["region", "landmark-one-main", "page-has-heading-one"];
  const found = await page.evaluate(`
    axe.run(
      { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
      {
        elementRef: true,
        rules: Object.fromEntries(
          ${JSON.stringify(off)}.map((id) => [id, { enabled: false }]),
        ),
      },
    ).then((r) => {
      const excused = ${JSON.stringify(excused)};
      const listed = r.incomplete.filter((v) =>
        excused.some(
          (u) => u.rule === v.id && v.nodes.every((n) => n.element.matches(u.only)),
        ),
      );
      const told = (v) => ({
        id: v.id,
        nodes: v.nodes.map((n) => {
          const checks = [...n.any, ...n.all, ...n.none];
          const keys = checks.map((c) => c.data?.messageKey).filter(Boolean);
          return {
            at: n.target.flat().join(" >> "),
            why: [...new Set(keys.length > 0 ? keys : checks.map((c) => c.id))].join(" "),
          };
        }),
      });
      return {
        violations: r.violations.map(told),
        incomplete: r.incomplete.filter((v) => !listed.includes(v)).map(told),
        listed: listed.map((v) => v.id),
      };
    })`);
  return ResultsSchema.parse(found);
}

/** What one drawn view breaks: nothing, or a line for each thing. */
async function problems(
  page: Page,
  view: View,
  whole: boolean,
  width: number,
): Promise<string[]> {
  const { violations, incomplete, listed } = await sweep(page, view, whole);
  const wide = await page.evaluate(() => document.documentElement.scrollWidth);
  return [
    ...violations.map((v) => said(v)),
    ...incomplete.map((v) => said(v, " (incomplete)")),
    ...undecided
      .filter((u) => u.view === view && !listed.includes(u.rule))
      .map((u) => `gone, remove its row: ${u.rule}`),
    ...(wide > width ? [`the page is ${String(wide)} wide`] : []),
  ];
}

test("the list of undecided results does not grow", () => {
  expect(undecided).toHaveLength(1);
});

const byName: Record<Engine, BrowserType> = { chromium, webkit };
const named: [string, BrowserType][] = engines.map((n) => [n, byName[n]]);

describe.each(named)("the built outputs in %s", (_name, type) => {
  let close: () => Promise<void> = () => Promise.resolve();
  let launch: () => Promise<Page> = () =>
    Promise.reject(new Error("not launched"));
  beforeAll(async () => {
    const browser = await type.launch();
    close = () => browser.close();
    launch = () => browser.newPage();
  });
  afterAll(() => close(), 30_000);

  describe.each(packagings)("$name", (packaging) => {
    let page: Page;
    beforeAll(async () => {
      page = await launch();
      await page.goto(packaging.url());
    });
    afterAll(() => page.close());

    // One load a view, at most: WebKit limits history writes.
    test.each(packaging.views)(
      "%s, in both themes at both widths",
      async (view) => {
        await packaging.draw(page, view);
        const found: string[] = [];
        for (const theme of ["light", "dark"] as const) {
          for (const width of [1440, 390]) {
            await page.setViewportSize({ width, height: 900 });
            await packaging.theme(page, theme);
            for (const problem of await problems(
              page,
              view,
              packaging.page,
              width,
            )) {
              found.push(`${theme} ${String(width)}: ${problem}`);
            }
          }
        }
        expect(found).toEqual([]);
      },
      60_000,
    );

    // The plants, put into the test's own drawn copy: a control with no name,
    // and a box wider than the window.
    test("a control with no name and a page too wide are found", async () => {
      await page.setViewportSize({ width: 390, height: 900 });
      await page.evaluate(() => {
        const nameless = document.createElement("button");
        nameless.id = "planted";
        const wide = document.createElement("div");
        wide.id = "planted-wide";
        wide.style.inlineSize = "500px";
        wide.style.blockSize = "1px";
        document.body.append(nameless, wide);
      });
      const found = await problems(page, "rules", packaging.page, 390);
      await page.evaluate(() => {
        document.querySelector("#planted")?.remove();
        document.querySelector("#planted-wide")?.remove();
      });
      expect(found).toContainEqual(expect.stringMatching(/^button-name: /));
      expect(found.join("\n")).toMatch(/the page is \d+ wide/);
    });
  });
});
