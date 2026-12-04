// ts.modules.4: importing the plugin's entry, in a page no other test has
// touched, defines no element, adds nothing to the page, starts no timer and
// makes no request. The page defines the element when it mounts.
import { expect, test, vi } from "vitest";

const pageNodes = (): string[] =>
  [...document.head.children, ...document.body.children].map(
    (node) => node.outerHTML,
  );

// A request the import could make: anything but the modules the test server
// sends for the import graph itself.
const requests = (): string[] =>
  performance
    .getEntriesByType("resource")
    .filter(
      (entry) =>
        entry instanceof PerformanceResourceTiming &&
        entry.initiatorType !== "script" &&
        entry.initiatorType !== "other" &&
        !/\.(js|mjs|ts|tsx|css)(\?|$)/.test(new URL(entry.name).pathname),
    )
    .map((entry) => entry.name);

test("importing the entry defines nothing, adds nothing, starts nothing and requests nothing", async () => {
  const before = pageNodes();
  const sheets = document.styleSheets.length;
  const asked = requests();
  const timers = [
    vi.spyOn(window, "setTimeout"),
    vi.spyOn(window, "setInterval"),
    vi.spyOn(window, "requestAnimationFrame"),
  ];
  const plugin = await import("../src/index.ts");
  for (const timer of timers) {
    expect(timer).not.toHaveBeenCalled();
    timer.mockRestore();
  }
  expect(typeof plugin.PortalExplorer).toBe("function");
  expect(customElements.get("gragas-explorer")).toBeUndefined();
  expect(pageNodes()).toEqual(before);
  expect(document.styleSheets.length).toBe(sheets);
  expect(requests()).toEqual(asked);
});
