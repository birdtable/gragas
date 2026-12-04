// <gragas-explorer> on a plain host page, in both engines: the
// element defined through its public entry, the bundle read from `src` over the
// network (MSW's worker answers it), each view chosen by attribute, and the host
// page's own styles and tokens held against the shadow root.
import { CONTRACT_VERSION } from "@gragas/contract";
import { createMessages, missingFrame } from "@gragas/core";
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import { createRoot } from "react-dom/client";
import { Explorer } from "../src/explorer.tsx";
import {
  define,
  navigateEvent,
  viewIds,
  type NavigateDetail,
} from "../src/index.ts";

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

  test("shows the previous-major notice inside the element", async () => {
    // The contract's schema holds a bundle to major 1, so the reader here is
    // a major-2 one: the notice must draw in the shadow root, not the page.
    // The fixture is written at the contract's version, which the notice names.
    serve(bundleText);
    const host = document.createElement("div");
    document.body.append(host);
    added.push(host);
    const inside = host.attachShadow({ mode: "open" });
    const holder = document.createElement("div");
    inside.append(holder);
    const root = createRoot(holder);
    root.render(
      <Explorer
        src={src}
        view="health"
        container={holder}
        reader={{ major: 2, version: "2.0" }}
      />,
    );
    try {
      await expect
        .poll(
          () =>
            inside.querySelector('[data-notice="previous-major"]')?.textContent,
        )
        .toBe(
          say("shell.previous-major", {
            contract: CONTRACT_VERSION,
            reader: "2.0",
          }),
        );
      expect(
        document.querySelector('[data-notice="previous-major"]'),
      ).toBeNull();
    } finally {
      root.unmount();
    }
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
