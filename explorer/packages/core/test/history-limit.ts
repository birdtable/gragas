// The one place the browser tests meet WebKit's limit on history writes.
// WebKit refuses a page's 101st history.pushState or replaceState within ten
// seconds with a SecurityError, counting every frame of the page together;
// Chromium does not, and a pull request runs no WebKit. Every browser test
// file holds the two to that rule, so a run that would fail on WebKit fails in
// Chromium too. Before each test it also waits until the window has room for
// that test's own writes, so the files of one run, which share the page, stay
// under the limit together. The window here slides, which is no looser than
// WebKit's. The count is kept on the page's top window.
import { beforeEach } from "vitest";

export const historyLimit = 100;
export const historySpanMs = 10_000;
// The writes a test may count on: a test waits until the window has this much
// room. The most one test wrote when this was set was 34 (the focus sweep), and
// every write more than that is waited for by each test after a full window. A
// test that writes more than this can be refused: split it, or raise this.
const roomPerTest = 40;

declare global {
  interface Window {
    historyWrites?: number[];
  }
}

const page = window.top;
if (page === null) throw new Error("a browser test runs in a page");
const times = (page.historyWrites ??= []);
const now = (): number => page.performance.now();

/** The writes of the last ten seconds, the older ones dropped. */
function held(): number {
  const at = now();
  while (times[0] !== undefined && at - times[0] > historySpanMs) {
    times.shift();
  }
  return times.length;
}

beforeEach(async () => {
  while (held() > historyLimit - roomPerTest) {
    const free = (times[0] ?? now()) + historySpanMs - now();
    await new Promise((done) => page.setTimeout(done, free + 1));
  }
});

for (const kind of ["pushState", "replaceState"] as const) {
  const write = History.prototype[kind];
  History.prototype[kind] = function limited(
    this: History,
    ...args: Parameters<History["pushState"]>
  ): void {
    if (held() >= historyLimit) {
      throw new DOMException(
        `Attempt to use history.${kind}() more than ${String(historyLimit)} times per ${String(historySpanMs / 1000)} seconds`,
        "SecurityError",
      );
    }
    times.push(now());
    write.apply(this, args);
  };
}
