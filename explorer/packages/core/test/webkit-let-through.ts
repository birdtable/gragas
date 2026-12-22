// The one let-through of the accessibility sweep. Owner: explorer. Reason: axe in
// WebKit on macOS cannot decide some contrasts. That covers the tests of
// element.test.tsx named whole below, and the low-contrast plant of
// axe-sweep.test.tsx. It runs out after its end date, when the list is red.

/** The last day the list holds, as a UTC date. */
export const letThroughEnds = "2027-01-05";

const rule = "color-contrast (incomplete)";
const sweep = "the accessibility sweep in a plain host page";
const frames = "the accessibility sweep of the frames with no view";

export const letThroughTests: readonly string[] = [
  `${sweep} > rulebooks in light at 1440`,
  `${sweep} > rulebooks in light at 390`,
  `${sweep} > rulebooks in dark at 1440`,
  `${sweep} > rulebooks in dark at 390`,
  `${frames} > missing in light at 1440`,
  `${frames} > missing in light at 390`,
  `${frames} > missing in dark at 1440`,
  `${frames} > missing in dark at 390`,
  `${frames} > refused in light at 1440`,
  `${frames} > refused in light at 390`,
  `${frames} > refused in dark at 1440`,
  `${frames} > refused in dark at 390`,
  "a light host page on a dark system > rulebooks is readable",
];

export interface Engine {
  /** The server's platform, never the user agent: WebKit on Linux calls
   * itself a Mac. */
  readonly platform: string;
  readonly browser: string;
  readonly today: Date;
}

export interface Run extends Engine {
  /** The test's whole name, its suites before it. */
  readonly test: string;
}

function holds(at: Engine): boolean {
  return (
    at.platform === "darwin" &&
    at.browser === "webkit" &&
    at.today.toISOString().slice(0, 10) <= letThroughEnds
  );
}

/** What the sweep calls the low-contrast plant here. It is expected exactly, so
 * the plant goes red the day axe can decide it there too. */
export function faintPair(at: Engine): string {
  return holds(at) ? rule : "color-contrast";
}

/** What of `found` stays a finding in this run. */
export function letThrough(
  found: readonly string[],
  run: Run,
  say: (line: string) => void,
): string[] {
  if (!holds(run) || !letThroughTests.includes(run.test)) return [...found];
  say(
    found.includes(rule)
      ? `let through, ${rule}: ${run.test}`
      : `no longer needs the let-through: ${run.test}`,
  );
  return found.filter((f) => f !== rule);
}
