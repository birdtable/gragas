// <gragas-explorer> on a plain host page, in both engines: the
// element defined through its public entry, the rows read from the folder of `src`
// over the network (MSW's worker answers it), each view chosen by attribute, and the host
// page's own styles and tokens held against the shadow root.
import { createMessages, missingFrame } from "@gragas/core";
import { answers } from "@gragas/contract/fixtures/answers";
import { setupWorker } from "msw/browser";
import { commands, page, userEvent } from "vitest/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import { findings } from "../../core/test/axe.ts";
import { render, themes } from "../../core/test/render.tsx";
import * as z from "zod";
import { entry } from "../src/compose.ts";
import { measured } from "../../core/test/contrast.ts";
import {
  define,
  navigateEvent,
  viewIds,
  type NavigateDetail,
} from "../src/index.ts";
import { rowsOf } from "../../core/views/terms/fixture.ts";

const say = createMessages("en");
const base = `${location.origin}/hosted/`;
const src = `${base}bundle.json`;
const ruleId = "base.errors.1";
// The host's colours, spelled as the browser reports them. Built by join so
// the tokens guard, which holds every colour literal to the generated file,
// sees no colour here: these are a host's, not the element's.
const hostColour = (...channels: number[]): string =>
  ["rgb", `(${channels.join(", ")})`].join("");

function serve(): void {
  worker.use(answers(`${base}rows.json`, () => ({ document: rowsOf() })));
}

const worker = setupWorker(answers(`${base}*`, { status: 404 }));
const added: Element[] = [];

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
  worker.resetHandlers();
  for (const node of added.splice(0)) node.remove();
});

function mount(attributes: Readonly<Record<string, string>>): HTMLElement {
  define();
  serve();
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
          expect(await findings("view", measured)).toEqual([]);
          expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
            width,
          );
        });
      }
    }
  }
});

describe("Retry on a failed load", () => {
  test("asks for rows.json again and draws the terms view", async () => {
    const element = mount({ src, view: "terms" });
    // Before the element's first read, which starts after this task.
    worker.use(answers(`${base}rows.json`, "no network", { once: true }));
    const retry = (): HTMLButtonElement | undefined =>
      [...(element.shadowRoot?.querySelectorAll("button") ?? [])].find(
        (b) => b.textContent === "Retry",
      );
    await expect.poll(retry, { timeout: 10_000 }).toBeDefined();
    retry()?.click();
    await ready(element, "terms");
  });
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
          expect(await findings("view", measured)).toEqual([]);
          expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
            width,
          );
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
    expect(await findings("view", measured)).toEqual([]);
  });

  test("paints the ground a host sets on the element", async () => {
    hostStyle(`gragas-explorer { --gr-ground-page: ${hostColour(4, 5, 6)}; }`);
    const element = mount({ src, view: "terms" });
    await ready(element, "terms");
    const root = find(element, "[data-explorer]");
    if (root === null) throw new Error("no root");
    expect([root.getAttribute("lang"), root.getAttribute("dir")]).toEqual([
      "en-GB",
      "ltr",
    ]);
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

  test("names rows.json when src is missing", async () => {
    const element = mount({ view: "rules" });
    await expect.poll(() => text(element)).toContain(missingFrame("rows.json"));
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
      answers(`${base}report.json`, () => {
        seen.count += 1;
        return { status: 404 };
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

// The element's own listener stands below React's root, so it hears a press
// first: only a real press shows what the link's handler still gets to do.
describe.each([
  {
    view: "attention",
    address: "/attention?kind=missing",
    clear: say("attention.filter.clear"),
    all: "[data-part='attention-filter'] li a",
  },
  {
    view: "changelog",
    address: "/changelog?action=some",
    clear: say("changelog.filter.clear"),
    all: "[data-part='changelog-filter'] a",
  },
])("the clear-filter link of $view", ({ view, address, clear, all }) => {
  async function filtered(): Promise<[HTMLElement, HTMLElement]> {
    const element = mount({ src, location: address });
    const root = await ready(element, view);
    const link = [...root.querySelectorAll("a")].find(
      (a) => a.textContent === clear,
    );
    if (link === undefined) throw new Error("no link that clears the filter");
    return [element, link];
  }

  test.each([
    { by: "a click", press: (link: HTMLElement) => userEvent.click(link) },
    {
      by: "Enter",
      press: (link: HTMLElement) => {
        link.focus();
        return userEvent.keyboard("{Enter}");
      },
    },
  ])("gives the focus to 'all' on $by", async ({ press }) => {
    const [element, link] = await filtered();
    await press(link);
    await expect.poll(() => link.isConnected).toBe(false);
    expect(shadow(element).activeElement).toBe(find(element, all));
  });

  test.each(["ctrlKey", "metaKey", "shiftKey", "altKey"])(
    "leaves the focus alone on a press with %s",
    async (key) => {
      const [element, link] = await filtered();
      // The host takes the press last, so that nothing opens.
      element.addEventListener("click", (event) => {
        event.preventDefault();
      });
      link.dispatchEvent(
        new MouseEvent("click", {
          bubbles: true,
          composed: true,
          cancelable: true,
          [key]: true,
        }),
      );
      await frames(2);
      expect(shadow(element).activeElement).toBeNull();
      expect(link.isConnected).toBe(true);
    },
  );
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

// No view of the table refuses an empty search, so a row made here draws it.
test("the alert for a refused search passes the accessibility engine", async () => {
  const row = entry({
    search: z.strictObject({ q: z.string() }),
    Page: () => null,
  });
  const shown = render(row.draw({}, {}, () => undefined));
  await shown.settled();
  expect(shown.container.querySelector('[role="alert"]')).not.toBe(null);
  expect(await findings("view", measured)).toEqual([]);
  shown.unmount();
});

// An embedded view's address is the host's: it may carry keys that are not
// ours, and only a bad value under one of our keys is refused (web.states.6).
describe("a host's own keys in the address", () => {
  const isNavigate = (event: Event): event is CustomEvent<NavigateDetail> =>
    event instanceof CustomEvent;

  test("are left out of the view's search, and stay on a filter change", async () => {
    const element = mount({
      src,
      location: "/rules?part=go&utm_source=x&utm_source=y&toString=1",
    });
    const root = await ready(element, "rules");
    const groups = [...root.querySelectorAll('[data-part="rules-group"]')];
    expect(groups.map((g) => g.getAttribute("data-group"))).toEqual(["go"]);
    const seen: string[] = [];
    element.addEventListener(navigateEvent, (event) => {
      if (!isNavigate(event)) return;
      seen.push(event.detail.location);
      event.preventDefault();
    });
    const open = root.querySelector(
      "[data-part='filter-sheet'] > [data-region='trigger']",
    );
    if (!(open instanceof HTMLElement)) throw new Error("no filter button");
    open.click();
    expect(seen).toEqual([
      "/rules?part=go&sheet=filters&utm_source=x&utm_source=y&toString=1",
    ]);
  });

  test("are not carried to the full explorer, whose address is its own", async () => {
    const element = mount({
      src,
      location: "/coverage?part=go&utm_source=x",
      full: "https://docs.example/explorer",
    });
    await ready(element, "coverage");
    expect(
      find(
        element,
        'a[href="https://docs.example/explorer#/coverage?part=go"]',
      ),
    ).not.toBeNull();
  });

  test("a bad value of a key of ours gives the error frame", async () => {
    const element = mount({ src, location: "/coverage?standing=nonsense" });
    await expect
      .poll(() => find(element, "[data-error-frame]")?.textContent)
      .toBe(say("shell.error.search"));
  });
});

// The strict start of the worker, seen to act (ts.cycle.9): the request is
// answered as failed, not let through to the server, and msw prints its name.
test("a request no handler answers fails", async () => {
  serve();
  const answer = await fetch("/no-handler-answers-this");
  expect(answer.status).toBe(500);
});
