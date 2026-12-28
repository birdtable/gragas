// The coverage route of a hosted copy, from the files it is served to the
// numbers on the page: the route asks for holds.json and the page reads it.
import { documentBlocks } from "@gragas/core";
import { answers } from "@gragas/contract/fixtures/answers";
import { setupWorker } from "msw/browser";
import { afterAll, beforeAll, expect, test } from "vitest";
import { holdsOf } from "../../core/test/holds.ts";
import { rowsOf } from "../../core/test/rows.ts";
import { mount, unmount } from "./app.tsx";

const base = `${location.origin}/hosted-holds/`;
const worker = setupWorker(
  answers(`${base}rows.json`, { text: JSON.stringify(rowsOf()) }),
  answers(`${base}holds.json`, { text: JSON.stringify(holdsOf()) }),
);

beforeAll(async () => {
  await worker.start({
    onUnhandledFrame: "error",
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
  });
});
afterAll(() => {
  unmount();
  worker.stop();
});

test("a project's numbers are shown on the coverage route of a hosted copy with a holds.json", async () => {
  mount({
    source: { base, inline: documentBlocks(document) },
    at: "/coverage",
  });
  await expect
    .poll(
      () =>
        document.querySelector('[data-part="coverage-project"] li')
          ?.textContent,
    )
    .toBe("held: 7");
});
