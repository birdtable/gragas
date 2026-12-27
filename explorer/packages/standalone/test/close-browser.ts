// The clean-up that closes a browser a journey launched. Pass closeLimit to the
// hook that calls it.
//
// What is known: Playwright's close waits 30 s for the browser to exit, then
// kills it and returns without an error. A hook limit of 30 s therefore ran out
// just as that kill began. The limit here is 60 s, so a browser that hangs on
// closing now passes, with its line in the log. Chromium has taken 30 s or more
// to close on Windows, and about 10 s on macOS while the release checks ran
// beside it. The cause of the slowness is unknown.
import { basename } from "node:path";

export const closeLimit = 60_000;

export interface Closable {
  readonly close: () => Promise<void>;
  readonly browserType: () => { readonly name: () => string };
}

/** Closes the browser and writes one line: the browser, the file, the seconds. */
export async function closeBrowser(
  browser: Closable,
  file: string,
  write: (line: string) => void = (line) => {
    process.stdout.write(line);
  },
  now: () => number = () => performance.now(),
): Promise<void> {
  const name = browser.browserType().name();
  const start = now();
  try {
    await browser.close();
  } finally {
    const seconds = ((now() - start) / 1000).toFixed(1);
    write(`browser close: ${name}, ${basename(file)}, ${seconds} s\n`);
  }
}
