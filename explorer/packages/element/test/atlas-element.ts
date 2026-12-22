// What the element and the two plugins share to walk the atlas: the rulebook
// served at one folder, and a page read out of the element's shadow root.
import { http, HttpResponse } from "msw";
import { setupWorker } from "msw/browser";
import { afterAll, beforeAll, expect, vi } from "vitest";
import type { Host, Loaded, Page } from "../../core/test/atlas-walk.ts";

export const folder = `${location.origin}/rulebook/`;

export const refuses: Host["refuses"] = {
  selector: '[data-view="error"]',
  says: "not offered in an embedded explorer",
};

/** Serves the folder for the file's tests; each load says what is in it. */
export function serveRulebook(): (documents: Loaded["documents"]) => void {
  let served: Loaded["documents"] = [];
  const worker = setupWorker(
    http.get(`${folder}:file`, ({ params }) => {
      const found = served.find((d) => d.file === params["file"]);
      return found === undefined
        ? new HttpResponse(null, { status: 404 })
        : HttpResponse.text(found.text, {
            headers: { "Content-Type": "application/json" },
          });
    }),
  );
  beforeAll(async () => {
    await worker.start({
      quiet: true,
      serviceWorker: { url: "/mockServiceWorker.js" },
    });
  });
  afterAll(() => {
    worker.stop();
  });
  return (documents) => {
    served = documents;
  };
}

/** Draws with `draw`, and reads the element it puts in `container`. */
export async function shadowPage(
  draw: () => ParentNode,
  address: () => string,
): Promise<Page> {
  // Watched from before the element draws, which is when it asks.
  const asked = vi.spyOn(window, "fetch");
  asked.mockClear();
  const container = draw();
  const shadow = (): ShadowRoot | null =>
    container.querySelector("gragas-explorer")?.shadowRoot ?? null;
  await expect.poll(shadow, { timeout: 10_000 }).not.toBeNull();
  const root = shadow();
  if (root === null) throw new Error("the element drew no shadow root");
  return {
    root,
    main: "[data-explorer]",
    text: () => root.textContent,
    address,
    strayed: () =>
      asked.mock.calls
        .map(([input]) =>
          input instanceof Request ? input.url : String(input),
        )
        .filter((url) => !url.startsWith(folder)),
  };
}
