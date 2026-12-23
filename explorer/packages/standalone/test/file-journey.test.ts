// The built page opened from a file (web.speed.4, web.speed.7):
// the one script and the policy run in a real engine from file://, with the
// fixture documents written into the blocks as the engine does. Every route
// renders, no request leaves the file, no policy violation and no console
// message are raised (gate/baselines.yaml allows none), and a script injected
// from another origin is refused by the policy.
import { readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { pathToFileURL, fileURLToPath } from "node:url";
import { chromium, webkit, type BrowserType, type Page } from "playwright";
import { engines as named, type Engine } from "../../../test/engines.ts";
import { afterAll, beforeAll, describe, expect, test } from "vitest";
import { buildPage, tags } from "./page-checks.ts";
import { guard, outsideRuns } from "./outside-guard.ts";

const fixture = (name: string): string =>
  readFileSync(
    fileURLToPath(
      new URL(
        `../../../../internal/host/assets/contract/fixture/${name}.json`,
        import.meta.url,
      ),
    ),
    "utf8",
  );
// The block the Go side wrote for a definition made to leave it
// (cmd/gragas/page_rows_test.go holds this file to what the program writes).
const hostileBlock = readFileSync(
  fileURLToPath(new URL("fixtures/hostile-rows.txt", import.meta.url)),
  "utf8",
).trimEnd();
const emptyRows =
  '<script type="application/json" data-file="rows.json"></script>';
const baselines = readFileSync(
  fileURLToPath(new URL("../../../../gate/baselines.yaml", import.meta.url)),
  "utf8",
);

/** A block's text, as the engine writes it: nothing can close the tag early. */
const safe = (json: string): string => json.replaceAll("<", "\\u003c");

function filled(html: string, docs: Record<string, string>): string {
  let page = html;
  for (const block of tags(html, "script")) {
    const file = block.attrs["data-file"];
    const text = file === undefined ? undefined : docs[file];
    if (text === undefined) continue;
    page = page.replace(
      `<script type="application/json" data-file="${file}"></script>`,
      `<script type="application/json" data-file="${file}">${safe(text)}</script>`,
    );
  }
  return page;
}

const routes = [
  "rules",
  "rulebooks",
  "tools",
  "coverage",
  "standing",
  "health",
  "changelog",
  "terms",
  "attention",
] as const;

interface Seen {
  requests: string[];
  responses: string[];
  console: string[];
  said: string[];
}

async function open(page: Page, url: string): Promise<Seen> {
  const seen: Seen = { requests: [], responses: [], console: [], said: [] };
  page.on("request", (r) => seen.requests.push(r.url()));
  page.on("response", (r) => seen.responses.push(r.url()));
  page.on("console", (m) => {
    seen.said.push(m.text());
    if (m.type() === "error" || m.type() === "warning") {
      seen.console.push(`${m.type()}: ${m.text()}`);
    }
  });
  page.on("pageerror", (e) => seen.console.push(`pageerror: ${e.message}`));
  await page.addInitScript(() => {
    const held: string[] = [];
    Object.defineProperty(window, "__violations", { value: held });
    document.addEventListener("securitypolicyviolation", (e) => {
      held.push(`${e.violatedDirective} ${e.blockedURI}`);
    });
  });
  await page.goto(url);
  return seen;
}

async function violationsOf(page: Page): Promise<string[]> {
  const text = await page.evaluate(() =>
    JSON.stringify(Reflect.get(window, "__violations") ?? []),
  );
  const held: unknown = JSON.parse(text);
  return Array.isArray(held) ? held.map(String) : [];
}

let url = "";
beforeAll(async () => {
  const out = await buildPage();
  const index = join(out, "index.html");
  writeFileSync(
    index,
    filled(readFileSync(index, "utf8"), {
      "report.json": fixture("report-clean"),
    }),
  );
  url = pathToFileURL(index).href;
}, 120_000);

// Each engine the run names (explorer/test/engines.ts: both unless
// GRAGAS_BROWSER_ENGINES names fewer, and a name not an engine ends the run).
const types: Record<Engine, BrowserType> = { chromium, webkit };
const runs = outsideRuns(named);
const watched = guard(import.meta.filename);

describe.each(runs)("the page from a file in %s, %s", (name, scheme) => {
  const type = types[name];
  let close: () => Promise<void> = () => Promise.resolve();
  let launch: () => Promise<Page> = () =>
    Promise.reject(new Error("not launched"));
  beforeAll(async () => {
    const browser = await type.launch();
    close = () => browser.close();
    launch = async () => {
      const page = await browser.newPage({ colorScheme: scheme });
      await watched.watch(page);
      return page;
    };
  });
  // Chromium can take about 10 s to exit while the release checks run beside
  // it on macOS (10.2 and 10.5 s measured, then a clean exit). Seen only there,
  // and the wait inside Chromium isn't identified. Playwright kills a browser
  // that hasn't left after 30 s, so a close that hangs still fails here.
  afterAll(() => close(), 30_000);

  test("the page is in the scheme asked for", async () => {
    const page = await launch();
    await open(page, `${url}#/rules`);
    expect(
      await page.evaluate(
        () => matchMedia("(prefers-color-scheme: dark)").matches,
      ),
    ).toBe(scheme === "dark");
    await page.close();
  });

  test("the guard sees an error, a throw and a rejection", async () => {
    const page = await launch();
    await open(page, `${url}#/rules`);
    await page.waitForSelector("main h1");
    await page.evaluate(() => {
      const { error: report } = console;
      report("planted error");
      setTimeout(() => {
        throw new Error("planted throw");
      });
      void Promise.reject(new Error("planted rejection"));
    });
    const found: string[] = [];
    await expect
      .poll(() => {
        found.push(...watched.drain());
        return found.join("\n");
      })
      .toMatch(/pageerror: unhandledrejection: Error: planted rejection/);
    expect(found).toContain("console.error: planted error");
    expect(found).toContain("pageerror: planted throw");
    await page.close();
  });

  test("the console allow list is empty", () => {
    expect(baselines).toMatch(/^console_allow: \[\]$/m);
  });

  test.each(routes)(
    "%s renders with no request, message or violation",
    async (route) => {
      const page = await launch();
      const seen = await open(page, `${url}#/${route}`);
      await page.waitForSelector("main h1");
      expect((await page.textContent("main h1"))?.trim()).not.toBe("");
      await page.waitForLoadState("networkidle");
      expect(seen.requests.filter((r) => !r.startsWith("file:"))).toEqual([]);
      expect(seen.console).toEqual([]);
      expect(await violationsOf(page)).toEqual([]);
      await page.close();
    },
  );

  test("a definition made to leave its block is shown as text, and runs nothing", async () => {
    const file = join(dirname(fileURLToPath(url)), "hostile.html");
    const built = readFileSync(fileURLToPath(url), "utf8");
    expect(built).toContain(emptyRows);
    writeFileSync(
      file,
      built.replace(emptyRows, () => hostileBlock),
    );
    const page = await launch();
    const seen = await open(page, `${pathToFileURL(file).href}#/terms`);
    await page.waitForSelector("#term-hostile");
    await page.waitForLoadState("networkidle");
    expect(
      await page.textContent('#term-hostile [data-part="terms-definition"]'),
    ).toBe(
      "</script><script>window.__ran=1</script><b>bold</b><img src=x onerror=window.__ran=2><!--",
    );
    expect(
      await page.locator("#term-hostile :is(script, b, img)").count(),
    ).toBe(0);
    expect(await page.evaluate(() => typeof Reflect.get(window, "__ran"))).toBe(
      "undefined",
    );
    expect(seen.console).toEqual([]);
    expect(await violationsOf(page)).toEqual([]);
    await page.close();
  });

  test("a script assigned from another origin is refused by trusted types", async () => {
    const page = await launch();
    await open(page, `${url}#/rules`);
    await page.waitForSelector("main h1");
    const outcome = await page.evaluate(() => {
      try {
        const s = document.createElement("script");
        s.src = "https://scripts.example.test/x.js";
        document.head.append(s);
        return "assigned";
      } catch (e) {
        return e instanceof TypeError ? "refused" : "other";
      }
    });
    expect(outcome).toBe("refused");
    // Planted on purpose: what it wrote is taken here.
    watched.drain();
    await page.close();
  });

  // WebKit on file:// does not match 'self' against the scheme as Chromium does:
  // from a file page it requests an https script the policy does not allow.
  // It does refuse an inline script, which both engines check.
  async function planted(tag: string): Promise<{ seen: Seen; page: Page }> {
    const file = join(
      dirname(fileURLToPath(url)),
      `planted-${Math.random().toString(36).slice(2)}.html`,
    );
    writeFileSync(
      file,
      readFileSync(fileURLToPath(url), "utf8").replace(
        "</body>",
        `${tag}</body>`,
      ),
    );
    const page = await launch();
    const seen = await open(page, pathToFileURL(file).href);
    await page.waitForSelector("main h1");
    await page.waitForLoadState("networkidle");
    return { seen, page };
  }

  test("a request to another origin is seen by the zero-request check", async () => {
    const { seen, page } = await planted(
      '<link rel="stylesheet" href="https://styles.example.test/a.css">',
    );
    expect(seen.requests.filter((r) => !r.startsWith("file:"))).not.toEqual([]);
    // Planted on purpose: what it wrote is taken here.
    watched.drain();
    await page.close();
  });

  test("a console error is seen by the empty allow list", async () => {
    const { seen, page } = await planted('<img src="./missing.png" alt="">');
    expect(seen.console).not.toEqual([]);
    expect(watched.drain()).not.toEqual([]);
    await page.close();
  });

  test("an inline script in the markup is refused by the policy", async () => {
    const { seen, page } = await planted(
      '<script>document.title = "ran"</script>',
    );
    expect(await page.title()).not.toBe("ran");
    const said = [...(await violationsOf(page)), ...seen.said].join("\n");
    expect(said).toMatch(/script-src|Refused to execute|violates/);
    // Planted on purpose: what it wrote is taken here.
    watched.drain();
    await page.close();
  });

  test.runIf(name === "chromium")(
    "a script tag in the markup from another origin is blocked by script-src",
    async () => {
      const { seen, page } = await planted(
        '<script src="https://scripts.example.test/x.js"></script>',
      );
      expect((await violationsOf(page)).join("\n")).toMatch(/script-src/);
      expect(seen.responses.filter((r) => r.startsWith("https://"))).toEqual(
        [],
      );
      // Planted on purpose: what it wrote is taken here.
      watched.drain();
      await page.close();
    },
  );
});
