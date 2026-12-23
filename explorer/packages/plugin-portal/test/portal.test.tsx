// The portal plugin's journeys in the sample portal: the page draws the rules
// and standing views in the portal's theme and its state survives a reload
// through the portal's URL; each of the eleven rulebook views is reachable and
// the here view is not; and the journeys atlas's seven embedded cases pass
// through the portal's page (its docs-portal plugin column).
import { fixtureDocuments } from "../../core/test/rows.ts";
import { viewIds } from "@gragas/element";
import { answers } from "../../core/test/answers.ts";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import { page } from "vitest/browser";
import { findings } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { measured } from "../../core/test/contrast.ts";
import { openPortal, portalInk } from "./sample-portal.tsx";

const folder = `${location.origin}/rulebook/`;
const ruleId = "go.errors.1";
const start = `${window.location.pathname}${window.location.search}`;

const reports = { count: 0 };
const worker = setupWorker(
  ...fixtureDocuments().map(({ file, text }) =>
    answers(`${folder}${file}`, { text }),
  ),
  answers(`${folder}report.json`, () => {
    reports.count += 1;
    return { status: 404 };
  }),
);
const open: { close(): void }[] = [];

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
  for (const portal of open.splice(0)) portal.close();
  window.history.replaceState(null, "", start);
});

function reload(): HTMLElement {
  for (const portal of open.splice(0)) portal.close();
  const portal = openPortal();
  open.push(portal);
  return portal.page;
}

function visit(path: string): HTMLElement {
  window.history.pushState(null, "", `/standards${path}`);
  return reload();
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

// Drawn in the portal's theme: some part takes its ink, and every part so
// drawn takes its font.
function inTheme(root: Element): void {
  const drawn = [...root.querySelectorAll("[data-part]")].filter(
    (node) => getComputedStyle(node).color === portalInk,
  );
  expect(drawn.length).toBeGreaterThan(0);
  expect(
    drawn.every((node) =>
      getComputedStyle(node).fontFamily.startsWith("PortalSans"),
    ),
  ).toBe(true);
}

const groups = (root: Element): (string | null)[] =>
  [...root.querySelectorAll('[data-part="rules-group"]')].map((g) =>
    g.getAttribute("data-group"),
  );

test("the page draws rules and standing in the portal's theme, and a reload keeps each", async () => {
  const page = visit("/rules?part=go");
  const list = await ready(page, "rules");
  expect(groups(list)).toEqual(["go"]);
  inTheme(list);
  expect(page.querySelector('nav[aria-label="Portal"]')).not.toBeNull();

  const link = list.querySelector(`a[href="#/rules/${ruleId}"]`);
  if (!(link instanceof HTMLElement)) throw new Error("no link to the rule");
  link.click();
  await ready(page, "rule");
  expect(window.location.pathname).toBe(`/standards/rules/${ruleId}`);

  window.history.back();
  await expect
    .poll(() => `${window.location.pathname}${window.location.search}`)
    .toBe("/standards/rules?part=go");
  expect(groups(await ready(reload(), "rules"))).toEqual(["go"]);

  const standing = await ready(visit("/standing"), "standing");
  inTheme(standing);
  inTheme(await ready(reload(), "standing"));
  expect(window.location.pathname).toBe("/standards/standing");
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

test.each(viewIds)("the page reaches the %s view", async (id) => {
  const page = visit(addresses[id]);
  await ready(page, id);
  expect(inside(page, '[data-state="refused"]')).toBeNull();
});

test("the page does not reach the here view", async () => {
  const page = visit("/here");
  await expect
    .poll(() => inside(page, '[data-state="refused"]'), { timeout: 10_000 })
    .not.toBeNull();
  expect(inside(page, '[data-view="here"]')).toBeNull();
});

// The journeys atlas's seven embedded cases, in the docs-portal plugin column:
// each view drawn through the portal's page, in its theme, with its filter in
// the portal's URL, and with no read of the project's report.
test.each<[string, string, (root: Element) => void]>([
  [
    "rules",
    "/rules?part=go",
    (root) => {
      expect(groups(root)).toEqual(["go"]);
    },
  ],
  [
    "rule",
    `/rules/${ruleId}`,
    (root) => {
      expect(root.textContent).toContain(ruleId);
    },
  ],
  [
    "tools",
    "/tools",
    (root) => {
      expect(root.textContent).not.toBe("");
    },
  ],
  [
    "coverage",
    "/coverage?part=go",
    (root) => {
      const rows = [...root.querySelectorAll('[data-part="coverage-part"]')];
      expect(rows.map((r) => r.getAttribute("data-part-slug"))).toEqual(["go"]);
    },
  ],
  [
    "standing",
    "/standing",
    (root) => {
      expect(
        root.querySelectorAll('[data-part="stacked-standing-bar"]').length,
      ).toBeGreaterThan(0);
    },
  ],
  [
    "health",
    "/health",
    (root) => {
      expect(root.querySelectorAll('[data-part="health-tile"]')).toHaveLength(
        7,
      );
    },
  ],
  [
    "terms",
    "/terms",
    (root) => {
      expect(
        root.querySelectorAll('[data-part="terms-term"]').length,
      ).toBeGreaterThan(0);
    },
  ],
])(
  "atlas: %s renders through the portal's page in its theme, with no report",
  async (id, path, shows) => {
    reports.count = 0;
    const root = await ready(visit(path), id);
    shows(root);
    inTheme(root);
    expect(reports.count).toBe(0);
  },
);

describe("the accessibility sweep in the sample portal", () => {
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
      const host = visit(at);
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

test("a key of the portal's own in the URL leaves the view's filter", async () => {
  const list = await ready(visit("/rules?part=go&utm_source=x"), "rules");
  expect(groups(list)).toEqual(["go"]);
});
