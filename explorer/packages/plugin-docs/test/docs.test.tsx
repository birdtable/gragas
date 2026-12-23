// The docs plugin's journey in the sample docs site: the route draws the
// filtered list in the site's theme from the address in the hash, a reload
// draws the same, Back returns, a deep link opens a rule, and each of the
// eleven rulebook views is reachable by the route; the here view is not.
import { fixtureDocuments } from "../../core/test/rows.ts";
import { viewIds } from "@gragas/element";
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { findings } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { measured } from "../../core/test/contrast.ts";
import { memoryHistory, openSite, siteInk } from "./sample-site.tsx";

const src = `${location.origin}/docs-site/bundle.json`;
const route = "/standards/explorer";
const ruleId = "go.errors.1";
const start = `${window.location.pathname}${window.location.search}`;

const worker = setupWorker(
  ...fixtureDocuments().map(({ file, text }) =>
    http.get(`${new URL(".", src).href}${file}`, () =>
      HttpResponse.text(text, {
        headers: { "Content-Type": "application/json" },
      }),
    ),
  ),
);
const open: { close(): void }[] = [];

beforeAll(async () => {
  await worker.start({
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterAll(() => {
  worker.stop();
});
afterEach(() => {
  for (const site of open.splice(0)) site.close();
  window.history.replaceState(null, "", start);
});

function visit(url: string): HTMLElement {
  window.history.pushState(null, "", url);
  const site = openSite(src);
  open.push(site);
  return site.page;
}

/** The site at a URL it keeps to itself, for a test that reads no address. */
function drawn(url: string): HTMLElement {
  const site = openSite(src, memoryHistory(url));
  open.push(site);
  return site.page;
}

function reload(): HTMLElement {
  for (const site of open.splice(0)) site.close();
  const site = openSite(src);
  open.push(site);
  return site.page;
}

function inside(page: Element, selector: string): Element | null {
  return (
    page
      .querySelector("gragas-explorer")
      ?.shadowRoot?.querySelector(selector) ?? null
  );
}

const viewRoot = (id: string): string =>
  id === "rules" ? '[data-part="rules-view"]' : `[data-view="${id}"]`;

async function ready(page: Element, id: string): Promise<Element> {
  await expect
    .poll(() => inside(page, viewRoot(id))?.getAttribute("data-state"), {
      timeout: 10_000,
    })
    .toBe("ready");
  const root = inside(page, viewRoot(id));
  if (root === null) throw new Error(`no ${id} view`);
  return root;
}

const groups = (root: Element): (string | null)[] =>
  [...root.querySelectorAll('[data-part="rules-group"]')].map((g) =>
    g.getAttribute("data-group"),
  );

test("the route draws the filtered list in the site's theme; reload and Back keep the address", async () => {
  const page = visit(`${route}#/rules?part=go`);
  const list = await ready(page, "rules");
  expect(groups(list)).toEqual(["go"]);
  const themed = [...list.querySelectorAll("[data-part]")].filter(
    (node) => getComputedStyle(node).color === siteInk,
  );
  expect(themed.length).toBeGreaterThan(0);
  expect(page.querySelector('nav[aria-label="Site"]')).not.toBeNull();

  const link = list.querySelector(`a[href="#/rules/${ruleId}"]`);
  if (!(link instanceof HTMLElement)) throw new Error("no link to the rule");
  link.click();
  const rule = await ready(page, "rule");
  expect(rule.textContent).toContain(ruleId);
  expect(window.location.pathname).toBe(route);
  expect(window.location.hash).toBe(`#/rules/${ruleId}`);

  const again = reload();
  expect((await ready(again, "rule")).textContent).toContain(ruleId);

  window.history.back();
  await expect.poll(() => window.location.hash).toBe("#/rules?part=go");
  expect(groups(await ready(again, "rules"))).toEqual(["go"]);
});

test("a deep link to a rule opens the rule view", async () => {
  const page = drawn(`${route}#/rules/${ruleId}`);
  expect((await ready(page, "rule")).textContent).toContain(ruleId);
});

const addresses: Record<(typeof viewIds)[number], string> = {
  rules: "/rules",
  rule: `/rules/${ruleId}`,
  relations: `/relations/rule/${ruleId}`,
  rulebooks: "/rulebooks",
  tools: "/tools",
  coverage: "/coverage",
  standing: "/standing",
  health: "/health",
  changelog: "/changelog",
  terms: "/terms",
  attention: "/attention",
};

test.each(viewIds)("the route reaches the %s view", async (id) => {
  const page = drawn(`${route}#${addresses[id]}`);
  await ready(page, id);
  expect(inside(page, '[data-state="refused"]')).toBeNull();
});

test("the route does not reach the here view", async () => {
  const page = drawn(`${route}#/here`);
  await expect
    .poll(() => inside(page, '[data-state="refused"]'), { timeout: 10_000 })
    .not.toBeNull();
  expect(inside(page, '[data-view="here"]')).toBeNull();
});

describe("the accessibility sweep in the sample docs site", () => {
  afterAll(async () => {
    await page.viewport(414, 896);
  });

  // One mount a view: WebKit refuses more than 100 history calls in 10 s.
  test.each(viewIds)("%s, in both themes at both widths", async (id) => {
    const at =
      id === "rule"
        ? `/rules/${ruleId}`
        : id === "relations"
          ? `/relations/rule/${ruleId}`
          : `/${id}`;
    // The element paints no ground: a host that asks for a theme draws its
    // page in it, with its own ink to match.
    const ground = document.createElement("style");
    document.head.append(ground);
    try {
      const host = drawn(`${route}#${at}`);
      await ready(host, id);
      const found: string[] = [];
      for (const theme of themes) {
        for (const width of [1440, 390]) {
          await page.viewport(width, 900);
          ground.textContent = `:root { color-scheme: ${theme} }
            body { background: Canvas; color: CanvasText }
            gragas-explorer { --gr-text-ink: CanvasText !important }`;
          host
            .querySelector("gragas-explorer")
            ?.setAttribute("data-theme", theme);
          await ready(host, id);
          for (const rule of await findings("view", measured)) {
            found.push(`${theme} ${String(width)}: ${rule}`);
          }
          const wide = document.documentElement.scrollWidth;
          if (wide > width) {
            found.push(
              `${theme} ${String(width)}: the page is ${String(wide)} wide`,
            );
          }
        }
      }
      expect(found).toEqual([]);
    } finally {
      ground.remove();
    }
  });
});
