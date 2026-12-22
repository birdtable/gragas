// The one file `gragas explorer --packaging element` writes, on a plain page:
// loading it defines the element, which reads the folder its src names. React
// is inside the file, so the page gives it nothing.
import { createMessages } from "@gragas/core";
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, expect, test } from "vitest";
import { commands } from "vitest/browser";
import { fixtureDocuments } from "../../core/test/rows.ts";

const say = createMessages("en");
const base = `${location.origin}/hosted-folder/`;

// The folder's documents, its rows from a rulebook's working files.
const worker = setupWorker(
  ...fixtureDocuments().map(({ file, text }) =>
    http.get(`${base}${file}`, () =>
      HttpResponse.text(
        file === "rows.json"
          ? text.replace('"released":true', '"released":false')
          : text,
        { headers: { "Content-Type": "application/json" } },
      ),
    ),
  ),
);
const added: Element[] = [];

beforeAll(async () => {
  await worker.start({
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
  await import(/* @vite-ignore */ await commands.builtFolder());
});
afterAll(() => {
  worker.stop();
});
afterEach(() => {
  worker.resetHandlers();
  for (const node of added.splice(0)) node.remove();
});

function mount(): ShadowRoot {
  const element = document.createElement("gragas-explorer");
  element.setAttribute("src", base);
  document.body.append(element);
  added.push(element);
  const root = element.shadowRoot;
  if (root === null) throw new Error("loading the file defined no element");
  return root;
}

test("a page that loads the file draws the folder's rules and marks them unreleased", async () => {
  const root = mount();
  await expect
    .poll(() => root.querySelector('[data-part="rules-view"]'), {
      timeout: 10_000,
    })
    .not.toBeNull();
  await expect.poll(() => root.textContent).toContain(say("shell.unreleased"));
});

test("a folder with no rows.json shows the element's error, not an empty view", async () => {
  worker.use(
    http.get(`${base}rows.json`, () => new HttpResponse(null, { status: 404 })),
  );
  const root = mount();
  await expect
    .poll(() => root.querySelector('[role="alert"]')?.textContent, {
      timeout: 10_000,
    })
    .toContain("rows.json");
  expect(root.querySelector('[data-part="rules-view"] table')).toBeNull();
});
