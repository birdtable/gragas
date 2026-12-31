// The accessibility sweep of the built outputs: the standalone page from a
// file, the iframe entry's page and the element's one file on a plain page,
// each view in both themes at 1440 and 390 px. The sweeps from source are
// axe-sweep.test.tsx, the element's and the plugins'; this one holds that what
// is built says the same. A violation fails, and so does a result the engine
// could not decide unless it is listed below, and no page is wider than its
// window. A text left undecided as partly obscured is measured here, by core's
// own measure, as the sweeps from source do.
import { readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import { createRequire } from "node:module";
import type { AddressInfo } from "node:net";
import { basename, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { chromium, webkit, type BrowserType, type Page } from "playwright";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { build } from "vite";
import * as z from "zod";
import { engines, type Engine } from "../../../test/engines.ts";
import { startBrowser, startLimit } from "../../../test/start-browser.ts";
import { addresses, type View } from "../../core/test/addresses.ts";
import { rowsOf } from "../../core/test/rows.ts";
import { closeBrowser, closeLimit } from "./close-browser.ts";
import { buildPage, tags } from "./page-checks.ts";

// The engine of the accessibility rules, from the package that depends on it.
const axeSource = readFileSync(
  createRequire(
    fileURLToPath(new URL("../../core/package.json", import.meta.url)),
  ).resolve("axe-core/axe.min.js"),
  "utf8",
);

/** core's measure of a text against its ground (contrast.ts), bundled as a
 * script for a built page, so that there is one measure and no copy of it. */
async function bundled(): Promise<string> {
  const result = await build({
    configFile: false,
    logLevel: "silent",
    build: {
      write: false,
      minify: false,
      lib: {
        entry: fileURLToPath(
          new URL("../../core/test/contrast.ts", import.meta.url),
        ),
        formats: ["iife"],
        name: "contrast",
      },
    },
  });
  const code = [result]
    .flat()
    .flatMap((o) => ("output" in o ? o.output : []))
    .map((o) => (o.type === "chunk" ? o.code : ""))
    .join("");
  if (code === "") throw new Error("contrast.ts was not bundled");
  return code;
}
let measure = "";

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
    views: all,
    url: () => iframeUrl,
    page: true,
    ...byAddress,
  },
  {
    name: "element",
    views: all,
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
  measure = await bundled();
  const standalone = await buildPage();
  folders.push(standalone);
  const index = join(standalone, "index.html");
  writeFileSync(
    index,
    filled(readFileSync(index, "utf8"), {
      "rows.json": rows,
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
  met: z.array(
    z.object({ at: z.string(), reason: z.string(), ratio: z.number() }),
  ),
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
 * `listed`. A text left undecided as partly obscured that the measure finds
 * met is left out too, and named in `met`; broken or open, it stays. */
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
  const found = await page.evaluate(`(() => {
    ${measure}
    return axe.run(
      { include: [["body"]], exclude: [["[data-base-ui-focus-guard]"]] },
      {
        elementRef: true,
        rules: Object.fromEntries(
          ${JSON.stringify(off)}.map((id) => [id, { enabled: false }]),
        ),
      },
    ).then((r) => {
      const excused = ${JSON.stringify(excused)};
      const met = [];
      const unmet = (v) => v.id !== "color-contrast" ? v.nodes : v.nodes.filter((n) => {
        const reason = n.any[0]?.data?.messageKey;
        const box = n.any[0]?.relatedNodes?.at(-1)?.element;
        const verdict = contrast.weighed(n.element, reason, box, ["elmPartiallyObscured"]);
        if (verdict !== "met") return true;
        met.push({
          at: n.target.flat().join(" >> "),
          reason,
          ratio: Math.round(contrast.ratio(n.element) * 100) / 100,
        });
        return false;
      });
      // Node by node, before the list: it wants every node of a rule to match.
      const left = r.incomplete
        .map((v) => ({ id: v.id, nodes: unmet(v) }))
        .filter((v) => v.nodes.length > 0);
      const listed = left.filter((v) =>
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
      const incomplete = left.filter((v) => !listed.includes(v)).map(told);
      return {
        violations: r.violations.map(told),
        incomplete,
        listed: listed.map((v) => v.id),
        met,
      };
    });
  })()`);
  return ResultsSchema.parse(found);
}

/** What one drawn view breaks: nothing, or a line for each thing. */
async function problems(
  page: Page,
  view: View,
  whole: boolean,
  width: number,
): Promise<string[]> {
  const { violations, incomplete, listed, met } = await sweep(
    page,
    view,
    whole,
  );
  for (const pair of met) {
    process.stdout.write(
      `${JSON.stringify({
        test: expect.getState().currentTestName,
        ...pair,
        found: "met",
      })}\n`,
    );
  }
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
    const browser = await startBrowser(type);
    close = () => closeBrowser(browser, import.meta.filename);
    launch = () => browser.newPage();
  }, startLimit);
  afterAll(() => close(), closeLimit);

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

    // Pairs the engine leaves partly obscured, planted: a line taller than its
    // box. The good one is met; a faint one, one over a box that takes no
    // pointer, and one in a shadow root with a box of the page over its end
    // stay.
    test("a partly obscured pair is left out only where it is met", async () => {
      await page.setViewportSize({ width: 390, height: 900 });
      await page.evaluate(() => {
        const sheet = document.createElement("div");
        sheet.id = "planted-sheet";
        sheet.style.cssText =
          "position: fixed; top: 0; left: 0; z-index: 2147483647; width: 300px; padding: 10px; background: #fff";
        const line =
          "margin: 0 0 30px; font: 20px/0.8 sans-serif; color: #000; background: #fff";
        const pair = (into: ParentNode, id: string, css: string): Element => {
          const p = document.createElement("p");
          p.id = id;
          p.style.cssText = css;
          p.textContent = "good words";
          into.append(p);
          return p;
        };
        pair(sheet, "planted-good", line);
        pair(sheet, "planted-faint", `${line}; color: #999`);
        const holder = document.createElement("div");
        holder.style.cssText = "position: relative; margin-bottom: 30px";
        const behind = document.createElement("div");
        behind.style.cssText =
          "position: absolute; top: 6px; left: 0; width: 300px; height: 8px; background: #000; pointer-events: none";
        holder.append(behind);
        pair(
          holder,
          "planted-behind",
          "position: relative; margin: 0; font: 20px/1 sans-serif; color: #000",
        );
        const host = document.createElement("div");
        host.id = "planted-host";
        const shadowed = pair(
          host.attachShadow({ mode: "open" }),
          "planted-shadowed",
          line,
        );
        sheet.append(holder, host);
        document.body.append(sheet);
        const words = document.createRange();
        words.selectNodeContents(shadowed);
        const at = words.getBoundingClientRect();
        const over = document.createElement("div");
        over.id = "planted-over";
        over.style.cssText = `position: fixed; z-index: 2147483647; top: ${String(at.top)}px; left: ${String(at.right - 6)}px; width: 12px; height: ${String(at.height)}px; background: #000`;
        document.body.append(over);
      });
      const { incomplete, met } = await sweep(page, "rules", packaging.page);
      await page.evaluate(() => {
        document.getElementById("planted-sheet")?.remove();
        document.getElementById("planted-over")?.remove();
      });
      const planted = (at: string): boolean => at.includes("planted");
      expect(met.map((m) => m.at).filter(planted)).toEqual(["#planted-good"]);
      const kept = incomplete
        .filter((v) => v.id === "color-contrast")
        .flatMap((v) => v.nodes)
        .filter((n) => planted(n.at))
        .map((n) => `${n.at} ${n.why}`)
        .sort();
      expect(kept).toEqual([
        expect.stringMatching(/planted-behind elmPartiallyObscured$/),
        expect.stringMatching(/planted-faint elmPartiallyObscured$/),
        expect.stringMatching(/planted-host.* elmPartiallyObscured$/),
      ]);
    });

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
