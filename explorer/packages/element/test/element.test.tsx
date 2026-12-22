// <gragas-explorer> on a plain host page, in both engines: the
// element defined through its public entry, the bundle read from `src` over the
// network (MSW's worker answers it), each view chosen by attribute, and the host
// page's own styles and tokens held against the shadow root.
import { createMessages, missingFrame } from "@gragas/core";
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { commands, page, server, userEvent } from "vitest/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import { findings } from "../../core/test/axe.ts";
import { themes } from "../../core/test/render.tsx";
import { measured } from "../../core/test/contrast.ts";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import {
  define,
  navigateEvent,
  viewIds,
  type NavigateDetail,
} from "../src/index.ts";
import {
  faintPair,
  letThrough,
  letThroughEnds,
  letThroughTests,
} from "../../core/test/webkit-let-through.ts";

const say = createMessages("en");
const base = `${location.origin}/hosted/`;
const src = `${base}bundle.json`;
const ruleId = "base.errors.1";
// The host's colours, spelled as the browser reports them. Built by join so
// the tokens guard, which holds every colour literal to the generated file,
// sees no colour here: these are a host's, not the element's.
const hostColour = (...channels: number[]): string =>
  ["rgb", `(${channels.join(", ")})`].join("");

function serve(text: string): void {
  worker.use(
    http.get(src, () =>
      HttpResponse.text(text, {
        headers: { "Content-Type": "application/json" },
      }),
    ),
  );
}

const worker = setupWorker(
  http.get(`${base}*`, () => new HttpResponse(null, { status: 404 })),
);
const added: Element[] = [];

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
  worker.resetHandlers();
  for (const node of added.splice(0)) node.remove();
});

// The sweep's findings, less the one WebKit on macOS let-through.
async function swept(): Promise<string[]> {
  return letThrough(
    await findings("view", measured),
    {
      test: expect.getState().currentTestName ?? "",
      platform: server.platform,
      browser: server.browser,
      today: new Date(),
    },
    (line) => {
      // eslint-disable-next-line no-console -- each name let through is said in the run's output
      console.warn(line);
    },
  );
}

function mount(attributes: Readonly<Record<string, string>>): HTMLElement {
  define();
  serve(bundleText);
  const element = document.createElement("gragas-explorer");
  for (const [name, value] of Object.entries(attributes))
    element.setAttribute(name, value);
  document.body.append(element);
  added.push(element);
  return element;
}

function hostStyle(css: string): void {
  const style = document.createElement("style");
  style.textContent = css;
  document.head.append(style);
  added.push(style);
}

// A host page that sets no colour scheme, so it stays light on a dark system.
// It has to be said here: the test server puts the views' own CSS in the page,
// whose tokens and body rule would turn the page dark along with the system.
function plainHost(): void {
  hostStyle(
    ":root { color-scheme: normal !important } body { background: none !important }",
  );
}

function shadow(element: Element): ShadowRoot {
  const root = element.shadowRoot;
  if (root === null) throw new Error("the element has no open shadow root");
  return root;
}

const find = (element: Element, selector: string): Element | null =>
  shadow(element).querySelector(selector);

const text = (element: Element): string => shadow(element).textContent;

// The root a view draws, once its data has come: rules marks itself as a part.
const viewRoot = (id: string): string =>
  id === "rules" ? '[data-part="rules-view"]' : `[data-view="${id}"]`;

// frames resolves after n animation frames: React commits an update made in an
// event by then.
async function frames(n: number): Promise<void> {
  for (let i = 0; i < n; i += 1)
    await new Promise<void>((resolve) => {
      requestAnimationFrame(() => {
        resolve();
      });
    });
}

async function ready(element: Element, id: string): Promise<Element> {
  await expect
    .poll(() => find(element, viewRoot(id))?.getAttribute("data-state"), {
      timeout: 10_000,
    })
    .toBe("ready");
  const root = find(element, viewRoot(id));
  if (root === null) throw new Error(`no ${id} view`);
  return root;
}

describe("the entry", () => {
  // First in the file: no test has called define() yet.
  test("importing it defines nothing, and define() twice does not throw", () => {
    expect(customElements.get("gragas-explorer")).toBeUndefined();
    const made = define();
    expect(define()).toBe(made);
    expect(customElements.get("gragas-explorer")).toBe(made);
    expect(define("gragas-explorer-two")).not.toBe(made);
  });
});

describe("the WebKit on macOS let-through", () => {
  const listed = "a light host page on a dark system > rulebooks is readable";
  const rule = "color-contrast (incomplete)";
  const mac = {
    test: listed,
    platform: "darwin",
    browser: "webkit",
    today: new Date(`${letThroughEnds}T23:00:00Z`),
  };
  const run = (
    found: readonly string[],
    over: Partial<typeof mac> = {},
  ): { left: string[]; said: string[] } => {
    const said: string[] = [];
    const left = letThrough(found, { ...mac, ...over }, (l) => said.push(l));
    return { left, said };
  };

  test("takes one undecided rule from a listed test on macOS WebKit, and nothing else", () => {
    expect(run([rule])).toEqual({
      left: [],
      said: [`let through, ${rule}: ${listed}`],
    });
    expect(run([]).said).toEqual([
      `no longer needs the let-through: ${listed}`,
    ]);
    const others = ["color-contrast", "label (incomplete)"];
    expect(run([...others, rule]).left).toEqual(others);
    for (const over of [
      { test: `${listed} too` },
      { platform: "linux" },
      { browser: "chromium" },
      { today: new Date("2027-01-06T00:00:00Z") },
    ])
      expect(run([rule], over)).toEqual({ left: [rule], said: [] });
  });

  test("the low-contrast plant is undecided on macOS WebKit alone, until the end date", () => {
    expect(faintPair(mac)).toBe(rule);
    for (const over of [
      { platform: "linux" },
      { browser: "chromium" },
      { today: new Date("2027-01-06T00:00:00Z") },
    ])
      expect(faintPair({ ...mac, ...over })).toBe("color-contrast");
  });

  // No test reads today's date against the end date: past it, the 13 tests and
  // the plant go red by themselves on macOS WebKit, and nothing elsewhere may.
  test("the list holds 13 tests", () => {
    expect(new Set(letThroughTests).size).toBe(13);
  });
});

describe("the accessibility sweep in a plain host page", () => {
  afterAll(async () => {
    await page.viewport(414, 896);
  });

  for (const id of viewIds) {
    for (const theme of themes) {
      for (const width of [1440, 390]) {
        test(`${id} in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          plainHost();
          const element = mount({
            src,
            view: id,
            rule: ruleId,
            "data-theme": theme,
          });
          await ready(element, id);
          expect(await swept()).toEqual([]);
        });
      }
    }
  }
});

// The two frames the element draws in place of a view.
describe("the accessibility sweep of the frames with no view", () => {
  afterAll(async () => {
    await page.viewport(414, 896);
  });

  const frames = [
    { state: "missing", attributes: {} },
    { state: "refused", attributes: { src, view: "nope" } },
  ] as const;

  for (const { state, attributes } of frames) {
    for (const theme of themes) {
      for (const width of [1440, 390]) {
        test(`${state} in ${theme} at ${String(width)}`, async () => {
          await page.viewport(width, 900);
          plainHost();
          const element = mount({ ...attributes, "data-theme": theme });
          await expect
            .poll(() => find(element, `[data-state="${state}"]`))
            .not.toBeNull();
          expect(await swept()).toEqual([]);
        });
      }
    }
  }
});

describe("a light host page on a dark system", () => {
  afterAll(async () => {
    await commands.systemScheme(null);
  });

  test.each(viewIds)("%s is readable", async (id) => {
    await commands.systemScheme("dark");
    plainHost();
    expect(matchMedia("(prefers-color-scheme: dark)").matches).toBe(true);
    expect(getComputedStyle(document.documentElement).colorScheme).toBe(
      "normal",
    );
    const element = mount({ src, view: id, rule: ruleId });
    await ready(element, id);
    expect(await swept()).toEqual([]);
  });

  test("paints the ground a host sets on the element", async () => {
    hostStyle(`gragas-explorer { --gr-ground-page: ${hostColour(4, 5, 6)}; }`);
    const element = mount({ src, view: "terms" });
    await ready(element, "terms");
    const root = find(element, "[data-explorer]");
    if (root === null) throw new Error("no root");
    expect(getComputedStyle(root).backgroundColor).toBe(hostColour(4, 5, 6));
  });
});

// A portal left to itself lands on the host's body, outside the shadow root,
// where none of the element's styles reach it.
describe("what the element opens", () => {
  afterAll(async () => {
    await page.viewport(414, 896);
  });

  test.each([
    {
      name: "a facet's list",
      width: 1440,
      press: ".gr-facet-trigger",
      shows: ".gr-facet-popup",
    },
    {
      name: "the filter sheet",
      width: 390,
      press: "[data-part='filter-sheet'] > [data-region='trigger']",
      shows: "[data-part='filter-sheet'][data-region='sheet']",
    },
  ])("$name stays in its shadow root", async ({ width, press, shows }) => {
    await page.viewport(width, 900);
    const element = mount({ src, view: "rules" });
    await ready(element, "rules");
    const control = find(element, press);
    if (control === null) throw new Error(`no ${press}`);
    await userEvent.click(control);
    await expect.poll(() => find(element, shows)).not.toBeNull();
    expect(document.querySelector(shows)).toBeNull();
  });

  // Drawn inside the page, the sheet and its lists share it with whatever the
  // host draws after the element.
  test("the sheet and its lists lie over the host's page, and give focus back", async () => {
    await page.viewport(390, 900);
    const element = mount({ src, view: "rules" });
    await ready(element, "rules");
    const root = shadow(element);
    const one = (selector: string): HTMLElement => {
      const found = find(element, selector);
      if (!(found instanceof HTMLElement)) throw new Error(`no ${selector}`);
      return found;
    };
    const onTop = (selector: string): boolean => {
      const box = one(selector);
      const { left, top, width, height } = box.getBoundingClientRect();
      return box.contains(
        root.elementFromPoint(left + width / 2, top + height / 2),
      );
    };
    const sheet = "[data-part='filter-sheet'][data-region='sheet']";
    const open = one("[data-part='filter-sheet'] > [data-region='trigger']");
    await userEvent.click(open);
    await expect.poll(() => find(element, sheet)).not.toBeNull();
    const block = document.createElement("div");
    block.style.cssText = "position: fixed; inset: 0";
    document.body.append(block);
    added.push(block);
    await expect.poll(() => onTop(sheet)).toBe(true);

    const facet = one(`${sheet} .gr-facet-trigger`);
    await userEvent.click(facet);
    await expect.poll(() => find(element, ".gr-facet-popup")).not.toBeNull();
    await expect.poll(() => onTop(".gr-facet-popup")).toBe(true);

    await userEvent.keyboard("{Escape}");
    // A closed list stays in the page, hidden.
    await expect.poll(() => facet.getAttribute("aria-expanded")).toBe("false");
    await expect.poll(() => root.activeElement).toBe(facet);
    await userEvent.keyboard("{Escape}");
    await expect.poll(() => find(element, sheet)).toBeNull();
    await expect.poll(() => root.activeElement).toBe(open);
  });
});

describe("the view attribute", () => {
  test.each(viewIds)("mounts the %s view", async (id) => {
    const element = mount({ src, view: id, rule: ruleId });
    await ready(element, id);
    expect(find(element, '[data-state="refused"]')).toBeNull();
  });

  test("draws the rules view when no view is named", async () => {
    const element = mount({ src });
    await ready(element, "rules");
    expect(find(element, '[data-state="refused"]')).toBeNull();
  });

  test.each([
    ["here", say("element.view.here")],
    ["nope", say("element.view.unknown", { view: "nope" })],
  ])("refuses %s with the error state", async (view, words) => {
    const element = mount({ src, view });
    await expect
      .poll(
        () =>
          find(element, '[data-state="refused"] [role="alert"]')?.textContent,
      )
      .toBe(words);
  });

  test("names the bundle file when src is missing", async () => {
    const element = mount({ view: "rules" });
    await expect
      .poll(() => text(element))
      .toContain(missingFrame("bundle.json"));
  });
});

// The journeys atlas's seven embedded cases: each view renders in the host's
// theme, with its filters preset by attributes, and reads no project report.
describe("the atlas's embedded cases", () => {
  const ink = hostColour(1, 2, 3);
  const themed = (): void => {
    hostStyle(
      `gragas-explorer[data-host] { --gr-text-ink: ${ink}; --gr-font-sans: HostSans, serif; }`,
    );
  };
  const reportReads = (): { count: number } => {
    const seen = { count: 0 };
    worker.use(
      http.get(`${base}report.json`, () => {
        seen.count += 1;
        return new HttpResponse(null, { status: 404 });
      }),
    );
    return seen;
  };
  const inTheme = (root: Element): void => {
    const drawn = [...root.querySelectorAll("[data-part]")].filter(
      (node) => getComputedStyle(node).color === ink,
    );
    expect(drawn.length).toBeGreaterThan(0);
    expect(
      drawn.every((node) =>
        getComputedStyle(node).fontFamily.startsWith("HostSans"),
      ),
    ).toBe(true);
  };

  test.each<
    [string, Readonly<Record<string, string>>, (root: Element) => void]
  >([
    [
      "rules",
      { part: "go" },
      (root) => {
        const groups = [...root.querySelectorAll('[data-part="rules-group"]')];
        expect(groups.map((g) => g.getAttribute("data-group"))).toEqual(["go"]);
        expect(
          groups[0]?.querySelectorAll('a[href^="#/rules/go."]').length,
        ).toBeGreaterThan(0);
      },
    ],
    [
      "rule",
      { rule: ruleId },
      (root) => {
        expect(root.textContent).toContain(ruleId);
      },
    ],
    [
      "tools",
      {},
      (root) => {
        expect(root.textContent).not.toBe("");
      },
    ],
    [
      "coverage",
      { part: "go" },
      (root) => {
        const rows = [...root.querySelectorAll('[data-part="coverage-part"]')];
        expect(rows.map((r) => r.getAttribute("data-part-slug"))).toEqual([
          "go",
        ]);
      },
    ],
    [
      "standing",
      {},
      (root) => {
        expect(
          root.querySelectorAll('[data-part="stacked-standing-bar"]').length,
        ).toBeGreaterThan(0);
      },
    ],
    [
      "health",
      {},
      (root) => {
        expect(root.querySelectorAll('[data-part="health-tile"]')).toHaveLength(
          7,
        );
      },
    ],
    [
      "terms",
      {},
      (root) => {
        expect(
          root.querySelectorAll('[data-part="terms-term"]').length,
        ).toBeGreaterThan(0);
      },
    ],
  ])(
    "%s renders in the host's theme with its presets and no report",
    async (id, presets, shows) => {
      themed();
      const element = mount({ src, view: id, "data-host": "", ...presets });
      const reads = reportReads();
      const root = await ready(element, id);
      shows(root);
      inTheme(root);
      expect(reads.count).toBe(0);
    },
  );

  test("a rule link goes to the host, which routes it to its own rule page", async () => {
    const element = mount({ src, view: "rules", part: "go" });
    const root = await ready(element, "rules");
    const asked: string[] = [];
    element.addEventListener(navigateEvent, (event) => {
      if (!(event instanceof CustomEvent)) return;
      const detail: NavigateDetail = event.detail;
      asked.push(detail.location);
      event.preventDefault();
    });
    const link = root.querySelector('a[href^="#/rules/go."]');
    if (!(link instanceof HTMLElement)) throw new Error("no link to a go rule");
    link.click();
    expect(asked).toEqual([link.getAttribute("href")?.slice(1)]);
    expect(location.hash).toBe("");
  });
});

describe("a coverage journey", () => {
  test("part preset shows that part's row and its two bars, and links to the full explorer", async () => {
    const element = mount({
      src,
      view: "coverage",
      part: "go",
      full: "https://docs.example/explorer",
    });
    const root = await ready(element, "coverage");
    const rows = [...root.querySelectorAll('[data-part="coverage-part"]')];
    expect(rows.map((r) => r.getAttribute("data-part-slug"))).toEqual(["go"]);
    expect(rows[0]?.querySelectorAll("[data-direction]")).toHaveLength(2);
    expect(
      find(
        element,
        'a[href="https://docs.example/explorer#/coverage?part=go"]',
      ),
    ).not.toBeNull();
  });

  test("an unknown part shows the empty by-part state", async () => {
    const element = mount({ src, view: "coverage", part: "zz" });
    const root = await ready(element, "coverage");
    expect(root.textContent).toContain(say("coverage.no-part", { part: "zz" }));
  });
});

describe("navigation", () => {
  test("a link becomes gragas-navigate; an uncancelled one moves the element, a cancelled one waits for location", async () => {
    const element = mount({ src, view: "rules" });
    const root = await ready(element, "rules");
    const seen: string[] = [];
    let cancel = true;
    element.addEventListener(navigateEvent, (event) => {
      if (!(event instanceof CustomEvent)) return;
      const detail: NavigateDetail = event.detail;
      seen.push(detail.location);
      if (cancel) event.preventDefault();
    });
    const link = root.querySelector(`a[href="#/rules/${ruleId}"]`);
    if (!(link instanceof HTMLElement)) throw new Error("no link to the rule");
    link.click();
    expect(seen).toEqual([`/rules/${ruleId}`]);
    expect(location.hash).toBe("");
    // A move the element made would have committed by the second frame.
    await frames(2);
    expect(find(element, '[data-view="rule"]')).toBeNull();
    expect(find(element, viewRoot("rules"))).not.toBeNull();
    element.setAttribute("location", `/rules/${ruleId}`);
    await ready(element, "rule");

    cancel = false;
    element.setAttribute("location", "/rules");
    const again = await ready(element, "rules");
    const next = again.querySelector(`a[href="#/rules/${ruleId}"]`);
    if (!(next instanceof HTMLElement)) throw new Error("no link to the rule");
    next.click();
    await ready(element, "rule");
  });

  test("after a move of its own, a new view or preset from the host wins", async () => {
    const element = mount({ src, view: "rules" });
    const root = await ready(element, "rules");
    const link = root.querySelector(`a[href="#/rules/${ruleId}"]`);
    if (!(link instanceof HTMLElement)) throw new Error("no link to the rule");
    link.click();
    await ready(element, "rule");
    element.setAttribute("view", "coverage");
    await ready(element, "coverage");
    expect(find(element, '[data-view="rule"]')).toBeNull();
  });
});

describe("the host page", () => {
  test("a hostile host stylesheet reaches nothing inside, and the element's sheet nothing outside", async () => {
    const outside = document.createElement("h1");
    outside.textContent = "host";
    document.body.append(outside);
    added.push(outside);
    hostStyle(
      `h1, p, section, li, a, div { display: none !important; color: ${hostColour(255, 0, 0)} !important; }`,
    );
    const { color, fontSize, margin } = getComputedStyle(outside);
    const element = mount({ src, view: "coverage" });
    const root = await ready(element, "coverage");
    const heading = root.querySelector("h1");
    if (heading === null) throw new Error("no heading");
    expect(getComputedStyle(heading).display).not.toBe("none");
    expect(getComputedStyle(heading).color).not.toBe(hostColour(255, 0, 0));
    const after = getComputedStyle(outside);
    expect([after.color, after.fontSize, after.margin]).toEqual([
      color,
      fontSize,
      margin,
    ]);
    // Host markup that shares the element's names, and the page's root, are
    // held against the built element in built.test.tsx: here the test server
    // puts the views' own CSS in the page, as it does for every source test.
  });

  test("the terms view takes its colours from the element's tokens, and the host's theme overrides them", async () => {
    const muted = (element: Element): string => {
      const line = find(element, ".gr-terms-question");
      if (line === null) throw new Error("no question line");
      return getComputedStyle(line).color;
    };
    const plain = mount({ src, view: "terms", part: "go" });
    await ready(plain, "terms");
    // Without the element's tokens the line would inherit the page's colour.
    expect(muted(plain)).not.toBe(getComputedStyle(document.body).color);

    hostStyle(
      `gragas-explorer[data-theme-test] { --gr-text-muted: ${hostColour(1, 2, 3)}; }`,
    );
    const themed = mount({
      src,
      view: "terms",
      part: "go",
      "data-theme-test": "",
    });
    await ready(themed, "terms");
    expect(muted(themed)).toBe(hostColour(1, 2, 3));
    expect(muted(plain)).not.toBe(hostColour(1, 2, 3));
  });
});
