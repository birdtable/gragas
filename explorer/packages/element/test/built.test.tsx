// The published element, not its source: the browser imports the library build
// a host's bundler gets (built-element.ts), in a page no other test of the
// element has touched. Importing it makes no request, adds nothing to the
// document, starts no timer and defines nothing. Once defined and drawn, none
// of its styles reach the host page: no stylesheet, no rule a host's own markup
// takes, no token on the page's root.
import { fixtureDocuments } from "../../core/test/rows.ts";
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { afterAll, beforeAll, expect, test, vi } from "vitest";
import { commands } from "vitest/browser";

const src = `${location.origin}/hosted-built/bundle.json`;
// The worker reports each request after the page makes it, in order: a request
// for this, made after the import, is reported after any the import made.
const sentinel = `${location.origin}/hosted-built/sentinel`;
const worker = setupWorker(
  ...fixtureDocuments().map(({ file, text }) =>
    http.get(`${new URL(".", src).href}${file}`, () =>
      HttpResponse.text(text, {
        headers: { "Content-Type": "application/json" },
      }),
    ),
  ),
  http.get(sentinel, () => new HttpResponse(null, { status: 204 })),
);
const requests: Request[] = [];
worker.events.on("request:start", ({ request }) => {
  requests.push(request);
});

beforeAll(async () => {
  await worker.start({
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterAll(() => {
  worker.stop();
});

// A JavaScript module the test server sends for the import graph. The worker
// sees those too, and its copy of the request no longer says it is a script's.
const isModule = (url: string): boolean => {
  const { origin, pathname } = new URL(url);
  return origin === location.origin && /\.(js|mjs)$/.test(pathname);
};

// What a page holds that a module could add to by being imported.
const pageNodes = (): string[] =>
  [...document.head.children, ...document.body.children].map(
    (node) => node.outerHTML,
  );

test("importing the built element is pure, and the drawn element styles nothing outside it", async () => {
  const path = await commands.builtElement();
  const before = pageNodes();
  const sheets = document.styleSheets.length;
  const timers = [
    vi.spyOn(window, "setTimeout"),
    vi.spyOn(window, "setInterval"),
    vi.spyOn(window, "requestAnimationFrame"),
  ];
  const sockets = vi.spyOn(window, "WebSocket");
  const seen = requests.length;
  const entry: unknown = await import(/* @vite-ignore */ path);
  await fetch(sentinel);
  await expect
    .poll(() => requests.slice(seen).some((r) => r.url === sentinel))
    .toBe(true);
  const asked = requests
    .slice(seen)
    .map((r) => r.url)
    .filter((url) => url !== sentinel && !isModule(url));
  const timed = timers.map((spy) => spy.mock.calls.length);
  const opened = sockets.mock.calls.length;
  vi.restoreAllMocks();
  expect(asked).toEqual([]);
  expect(timed).toEqual([0, 0, 0]);
  expect(opened).toBe(0);
  expect(pageNodes()).toEqual(before);
  expect(document.styleSheets.length).toBe(sheets);
  expect(customElements.get("gragas-explorer")).toBeUndefined();

  if (
    typeof entry !== "object" ||
    entry === null ||
    !("define" in entry) ||
    typeof entry.define !== "function"
  )
    throw new Error("the built entry exports no define()");
  Reflect.apply(entry.define, undefined, []);
  const element = document.createElement("gragas-explorer");
  element.setAttribute("src", src);
  element.setAttribute("view", "rules");
  document.body.append(element);
  await expect
    .poll(
      () =>
        element.shadowRoot
          ?.querySelector('[data-part="rules-view"]')
          ?.getAttribute("data-state"),
      { timeout: 10_000 },
    )
    .toBe("ready");

  // Host markup that shares the element's own names takes none of its rules,
  // and the tokens stay on the element, not the page's root.
  const twin = document.createElement("span");
  twin.className = "gr-hidden";
  twin.setAttribute("data-part", "rule");
  twin.textContent = "host";
  document.body.append(twin);
  expect(getComputedStyle(twin).position).toBe("static");
  expect(
    getComputedStyle(document.documentElement).getPropertyValue(
      "--gr-text-ink",
    ),
  ).toBe("");
  expect(document.styleSheets.length).toBe(sheets);
  element.remove();
  twin.remove();
});
