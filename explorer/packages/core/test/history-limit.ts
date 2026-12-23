// The one place the browser tests meet WebKit's limit on history writes.
// WebKit refuses a page's 101st history.pushState or replaceState within ten
// seconds with a SecurityError, counting every frame of the page together;
// Chromium does not, and a pull request runs no WebKit. So in both engines a
// test has room for roomPerTest writes and the next one is refused, however
// full the window is, and the test is red even where the product catches the
// refusal; one caught as a file loads or in its first beforeAll reddens the
// file's first test. In WebKit alone, a file waits before it loads, and before each
// test, until the window has that room, so the files of one run, which share
// the page, stay under the limit together: what a file writes as it loads and
// in beforeAll, and what a test and the hooks after it write, each follow such
// a wait. The window here slides, which is no looser than WebKit's. The count
// is kept on the page's top window.
import { afterEach, beforeEach } from "vitest";
import { server } from "vitest/browser";

export const historyLimit = 100;
export const historySpanMs = 10_000;
// The most one test wrote when this was set was 34 (the focus sweep).
export const roomPerTest = 40;

declare global {
  interface Window {
    historyWrites?: number[];
  }
}

const top = window.top;
if (top === null) throw new Error("a browser test runs in a page");
const page: NonNullable<Window["top"]> = top;
const times = (page.historyWrites ??= []);
const now = (): number => page.performance.now();
const limited = server.browser === "webkit";

/** The writes of the last ten seconds, the older ones dropped. */
function held(): number {
  const at = now();
  while (times[0] !== undefined && at - times[0] > historySpanMs) {
    times.shift();
  }
  return times.length;
}

async function room(): Promise<void> {
  while (limited && held() > historyLimit - roomPerTest) {
    const free = (times[0] ?? now()) + historySpanMs - now();
    await new Promise((done) => page.setTimeout(done, free + 1));
  }
}

/** The writes since the last wait's place: the file's load or a test's start. */
let wrote = 0;
/** A write was refused and no test has failed for it yet. */
let unreported = false;
const tooMany = (): string =>
  `a test, or a file before its first test, has room for ${String(roomPerTest)} history writes, and more were made: split it, or raise roomPerTest (history-limit.ts)`;

function report(): void {
  if (!unreported) return;
  unreported = false;
  throw new Error(tooMany());
}

await room();

beforeEach(async () => {
  report();
  await room();
  wrote = 0;
});

afterEach(report);

for (const kind of ["pushState", "replaceState"] as const) {
  const write = History.prototype[kind];
  History.prototype[kind] = function counted(
    this: History,
    ...args: Parameters<History["pushState"]>
  ): void {
    wrote += 1;
    if (wrote > roomPerTest) {
      unreported = true;
      throw new DOMException(tooMany(), "SecurityError");
    }
    if (limited) {
      if (held() >= historyLimit) {
        throw new DOMException(
          `Attempt to use history.${kind}() more than ${String(historyLimit)} times per ${String(historySpanMs / 1000)} seconds`,
          "SecurityError",
        );
      }
      times.push(now());
    }
    write.apply(this, args);
  };
}
