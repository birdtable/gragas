// The coverage route of a hosted copy, from the address it is opened by to what
// the page shows: it asks for holds.json only where the host's word is there.
import { declaredHolds, documentBlocks } from "@gragas/core";
import { answers } from "@gragas/contract/fixtures/answers";
import { setupWorker } from "msw/browser";
import { afterAll, afterEach, beforeAll, expect, test } from "vitest";
import { holdsOf } from "../../core/test/holds.ts";
import { rowsOf } from "../../core/test/rows.ts";
import { mount, unmount } from "./app.tsx";

const base = `${location.origin}/hosted-holds/`;
const bare = `${location.origin}/hosted-no-holds/`;
const rows = { text: JSON.stringify(rowsOf()) };
const worker = setupWorker(
  answers(`${base}rows.json`, rows),
  answers(`${base}holds.json`, { text: JSON.stringify(holdsOf()) }),
  answers(`${bare}rows.json`, rows),
  answers(`${bare}holds.json`, { status: 404 }),
);
const asked: string[] = [];

beforeAll(async () => {
  worker.events.on("request:start", ({ request }) => {
    asked.push(new URL(request.url).pathname);
  });
  await worker.start({
    onUnhandledFrame: "error",
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterEach(() => {
  unmount();
  asked.length = 0;
});
afterAll(() => {
  worker.stop();
});

function open(from: string, search: string): void {
  const holds = declaredHolds(search);
  mount({
    source: { base: from, inline: documentBlocks(document), holds },
    at: "/coverage",
  });
}
const part = (selector: string): string | undefined =>
  document.querySelector(selector)?.textContent;

test("with the host's word, a project's numbers are shown", async () => {
  open(base, "?holds=1");
  await expect
    .poll(() => part('[data-part="coverage-project"] li'))
    .toBe("held: 7");
});

test("without the word no holds.json is asked for", async () => {
  open(bare, "");
  await expect
    .poll(() => part('[data-part="coverage-ratios"] h2'))
    .toBe("The two ratios");
  expect(part('[data-part="coverage-project"]')).toBeUndefined();
  // The page's own fonts are asked for when they are first drawn, at any moment.
  expect(asked.filter((path) => path.startsWith("/hosted-no-holds/"))).toEqual([
    "/hosted-no-holds/rows.json",
  ]);
  expect(asked.filter((path) => path.endsWith("/holds.json"))).toEqual([]);
});

test("with the word and no file, the page says it could not be read", async () => {
  open(bare, "?holds=1");
  await expect
    .poll(() => part('[data-part="coverage-project"]'))
    .toContain("holds.json could not be read.");
});
