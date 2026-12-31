// The iframe in a host page (S38): the sample host page on
// one origin, the iframe output on another, the fixture release served beside
// the explorer as a host would. The host receives a ready message and height
// messages from the frame only, the frame grows to fit, focus and title follow
// a route change inside it, the eleven rulebook views open in embed mode with
// no chrome. A test server stands in for the host's; the engine serves
// nothing.
import { readFileSync, writeFileSync } from "node:fs";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";
import {
  chromium,
  webkit,
  type BrowserType,
  type Frame,
  type Page,
} from "playwright";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { engines, type Engine } from "../../../test/engines.ts";
import { startBrowser, startLimit } from "../../../test/start-browser.ts";
import { closeBrowser, closeLimit } from "./close-browser.ts";
import { buildPage } from "./page-checks.ts";
import { guard, outsideRuns } from "./outside-guard.ts";
import * as z from "zod";
import { rowsOf } from "../../core/test/rows.ts";

const HeardListSchema = z.array(
  z.object({ origin: z.string(), data: z.unknown() }),
);
type Heard = z.infer<typeof HeardListSchema>[number];
const HeightSchema = z.object({
  type: z.literal("gragas:height"),
  height: z.number(),
});

const host = fileURLToPath(
  new URL("../samples/iframe-host.html", import.meta.url),
);
const embedConfig = fileURLToPath(
  new URL("../vite.embed.config.ts", import.meta.url),
);

const types: Readonly<Record<string, string>> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript",
  ".css": "text/css",
  ".json": "application/json",
  ".woff2": "font/woff2",
};

/** Serves `files(path)` on 127.0.0.1 at a free port; returns its origin. */
async function serve(
  files: (path: string) => string | undefined,
): Promise<{ origin: string; server: Server }> {
  const server = createServer((req, res) => {
    const path = new URL(req.url ?? "/", "http://x").pathname;
    const file = files(path);
    if (file === undefined) {
      res.writeHead(404).end();
      return;
    }
    res.writeHead(200, {
      "content-type": types[extname(file)] ?? "application/octet-stream",
    });
    res.end(readFileSync(file));
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const address: string | AddressInfo | null = server.address();
  if (address === null || typeof address === "string") {
    throw new Error("no port");
  }
  const { port } = address;
  return { origin: `http://127.0.0.1:${port}`, server };
}

/** A path under a folder, or nothing when it climbs out of it. */
function under(dir: string, path: string): string {
  const file = normalize(join(dir, path));
  if (!file.startsWith(dir)) throw new Error(`outside: ${path}`);
  return file;
}

// The eleven rulebook views (spec S16), with a fixture rule for the two that
// take one.
const views = [
  "/rules",
  "/rules/base.errors.1",
  "/relations/rule/base.errors.1",
  "/rulebooks",
  "/tools",
  "/coverage",
  "/standing",
  "/health",
  "/changelog",
  "/terms",
  "/attention",
] as const;

let hostOrigin = "";
let explorerOrigin = "";
const servers: Server[] = [];
beforeAll(async () => {
  const out = await buildPage(embedConfig);
  // The page's rows, served beside the page.
  writeFileSync(join(out, "rows.json"), JSON.stringify(rowsOf()));
  const explorer = await serve((path) => {
    const name = path.replace(/^\/explorer\//, "");
    if (name === path) return undefined;
    const file = under(out, name);
    try {
      readFileSync(file);
      return file;
    } catch {
      return undefined;
    }
  });
  const page = await serve((path) =>
    path === "/host.html" ? host : undefined,
  );
  servers.push(explorer.server, page.server);
  explorerOrigin = explorer.origin;
  hostOrigin = page.origin;
}, 120_000);
afterAll(async () => {
  await Promise.all(
    servers.map((s) => new Promise<void>((done) => s.close(() => done()))),
  );
});

interface Opened {
  readonly page: Page;
  readonly frame: Frame;
  readonly problems: string[];
}

// Each engine the run names: both unless GRAGAS_BROWSER_ENGINES names fewer
// (explorer/test/engines.ts, which ends the run on a name that is not one).
const byName: Record<Engine, BrowserType> = { chromium, webkit };
const runs = outsideRuns(engines);
const watched = guard(import.meta.filename);

describe.each(runs)("the iframe in a host page in %s, %s", (name, scheme) => {
  const type = byName[name];
  let close: () => Promise<void> = () => Promise.resolve();
  let launch: () => Promise<Page> = () =>
    Promise.reject(new Error("not launched"));
  beforeAll(async () => {
    const browser = await startBrowser(type);
    close = () => closeBrowser(browser, import.meta.filename);
    launch = async () => {
      const page = await browser.newPage({
        viewport: { width: 1000, height: 600 },
        colorScheme: scheme,
      });
      await watched.watch(page);
      return page;
    };
  }, startLimit);
  afterAll(() => close(), closeLimit);

  async function open(route: string): Promise<Opened> {
    const page = await launch();
    const problems: string[] = [];
    page.on("console", (m) => {
      if (m.type() === "error" || m.type() === "warning") {
        problems.push(`${m.type()}: ${m.text()}`);
      }
    });
    page.on("pageerror", (e) => problems.push(`pageerror: ${e.message}`));
    // The test's own ear on the host: every message, with its origin.
    await page.addInitScript(() => {
      const heard: unknown[] = [];
      Object.defineProperty(window, "__heard", { value: heard });
      window.addEventListener("message", (e) => {
        heard.push({ origin: e.origin, data: e.data });
      });
    });
    const explorer = `${explorerOrigin}/explorer/index.html`;
    await page.goto(
      `${hostOrigin}/host.html?explorer=${encodeURIComponent(explorer)}&route=${encodeURIComponent(route)}`,
    );
    const handle = await page.waitForSelector("#explorer");
    const frame = await handle.contentFrame();
    if (frame === null) throw new Error("no frame");
    await frame.waitForSelector("main h1");
    return { page, frame, problems };
  }

  async function heard(page: Page): Promise<Heard[]> {
    const text = await page.evaluate(() =>
      JSON.stringify(Reflect.get(window, "__heard") ?? []),
    );
    return HeardListSchema.parse(JSON.parse(text));
  }

  /** Waits until the frame's height is its content's, as the host set it. */
  // The host cannot read a frame of another origin, so the content's height
  // is read inside the frame and the frame's own on the host.
  const frameHeight = (o: Opened): Promise<number> =>
    o.page.evaluate(
      () =>
        document.querySelector("#explorer")?.getBoundingClientRect().height ??
        0,
    );
  const contentHeight = (o: Opened): Promise<number> =>
    o.frame.evaluate(() =>
      Math.ceil(document.body.getBoundingClientRect().height),
    );

  /** Waits until the frame is as tall as its content, as the host set it. */
  async function settled(o: Opened): Promise<number> {
    try {
      await expect
        .poll(
          async () =>
            Math.abs((await frameHeight(o)) - (await contentHeight(o))),
          { timeout: 10_000 },
        )
        .toBeLessThanOrEqual(1);
    } catch (cause) {
      const heights = `the frame is ${await frameHeight(o)} px high and its content ${await contentHeight(o)} px`;
      throw new Error(
        `${heights}; the host heard ${JSON.stringify(await heard(o.page))}`,
        { cause },
      );
    }
    return frameHeight(o);
  }

  /** Writes the first height the host heard, to tell whether it was 0. */
  async function writeFirstHeight(o: Opened, route: string): Promise<void> {
    const first = (await heard(o.page))
      .map((m) => HeightSchema.safeParse(m.data))
      .find((m) => m.success);
    process.stdout.write(
      `first height posted: ${name}, ${scheme}, ${route}, ${first?.data.height ?? "none"}\n`,
    );
  }

  test("the host hears ready, then heights, from the frame's origin only, and the frame grows to fit", async () => {
    const o = await open("/rules");
    const height = await settled(o);
    await writeFirstHeight(o, "/rules");
    expect(height).toBeGreaterThan(150);
    const messages = await heard(o.page);
    expect(messages.length).toBeGreaterThanOrEqual(2);
    expect(messages.every((m) => m.origin === explorerOrigin)).toBe(true);
    expect(messages[0]?.data).toEqual({ type: "gragas:ready" });
    for (const m of messages.slice(1)) {
      expect(m.data).toEqual({
        type: "gragas:height",
        height: expect.schemaMatching(z.number().positive()),
      });
    }
    expect(o.problems).toEqual([]);
    await o.page.close();
  });

  test("the frame is in the scheme asked for", async () => {
    const o = await open("/rules");
    expect(
      await o.frame.evaluate(
        () => matchMedia("(prefers-color-scheme: dark)").matches,
      ),
    ).toBe(scheme === "dark");
    await o.page.close();
  });

  test("embed mode hides the chrome and keeps the route", async () => {
    const o = await open("/tools");
    expect(await o.frame.locator("[data-shell][data-embed]").count()).toBe(1);
    expect(await o.frame.locator("header, footer, nav, .gr-skip").count()).toBe(
      0,
    );
    expect(await o.frame.evaluate(() => window.location.hash)).toMatch(
      /^#\/tools/,
    );
    await o.page.close();
  });

  test("a route change inside the frame moves focus to its heading, retitles it and resizes it", async () => {
    const o = await open("/health");
    const before = await settled(o);
    await writeFirstHeight(o, "/health");
    await o.frame.evaluate(() => {
      window.location.hash = "#/rules";
    });
    await o.frame.waitForFunction(() => document.title.startsWith("Rules "));
    expect(
      await o.frame.evaluate(() => document.activeElement?.tagName ?? ""),
    ).toBe("H1");
    await expect
      .poll(() => frameHeight(o), { timeout: 10_000 })
      .not.toBe(before);
    expect(await settled(o)).not.toBe(before);
    expect(o.problems).toEqual([]);
    await o.page.close();
  });

  test.each(views)("%s opens in the frame in embed mode", async (route) => {
    const o = await open(route);
    const heading = (await o.frame.textContent("main h1"))?.trim() ?? "";
    expect(heading).not.toBe("");
    expect(heading).not.toBe("Page not found");
    // The view itself, not the shell's data frame or an error page.
    expect(await o.frame.locator('main [data-view="data"]').count()).toBe(0);
    expect(
      await o.frame.locator('main [data-part="error-frame"]').count(),
    ).toBe(0);
    expect(await o.frame.locator("[data-shell][data-embed]").count()).toBe(1);
    expect(o.problems).toEqual([]);
    await o.page.close();
  });

  // A crafted link to the sample host: a script address in its frame would run
  // with the host's origin. The page frames only an http or https address.
  test.each([
    "javascript:top.document.title='ran';void 0//",
    "data:text/html,<script>top.document.title='ran'</script>",
  ])("the sample host frames no %s address", async (address) => {
    const page = await launch();
    await page.goto(
      `${hostOrigin}/host.html?explorer=${encodeURIComponent(address)}`,
    );
    expect(await page.getAttribute("#explorer", "src")).toBeNull();
    expect(await page.title()).toBe("A page that embeds the rulebook explorer");
    await page.close();
  });
});
