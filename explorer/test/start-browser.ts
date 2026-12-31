// The one place an explorer test starts a browser itself; test/launches.test.ts
// refuses a launch anywhere else.
//
// On Windows Chromium's headless shell sets up logging in its browser process
// alone, so a child that logs writes debug.log beside the executable, and no
// flag or variable moves it. Started from the pinned browsers folder that file
// lands in a tree the pin check holds to its digest. So Chromium starts from a
// copy of its folder in a temp folder of its own, on every system alike, and
// the log goes there and is removed with it.
import {
  constants,
  cpSync,
  existsSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { chromium, type Browser, type BrowserType } from "playwright";

// headlessShell is the executable Playwright starts for a headless Chromium.
// Its public API names the full Chromium alone, <root>/chromium-<revision>/...,
// so the shell is found beside it.
export function headlessShell(full: string): string {
  let folder = full;
  while (!/^chromium-\d+$/.test(basename(folder))) {
    if (folder === dirname(folder))
      throw new Error(`${full} is not in a chromium-<revision> folder`);
    folder = dirname(folder);
  }
  const revision = basename(folder).slice("chromium-".length);
  const shell = join(dirname(folder), `chromium_headless_shell-${revision}`);
  for (const platform of readdirSync(shell, { withFileTypes: true })) {
    if (!platform.isDirectory()) continue;
    const inside = join(shell, platform.name);
    const name = readdirSync(inside).find((file) =>
      /^(chrome-)?headless[-_]shell(\.exe)?$/.test(file),
    );
    if (name !== undefined) return join(inside, name);
  }
  throw new Error(`no headless shell in ${shell}`);
}

// The limit for a hook that starts a browser: pass it to the hook. The copy is
// about 205 MB, and a hook's own default limit is 10 s.
export const startLimit = 60_000;

export async function startBrowser(type: BrowserType): Promise<Browser> {
  if (type.name() !== chromium.name()) return type.launch();
  const executable = headlessShell(type.executablePath());
  const copy = mkdtempSync(join(tmpdir(), "gragas-shell-"));
  const remove = (): void => {
    // Trial only, never merged: the text of debug.log in this test's own copy.
    const log = join(copy, "debug.log");
    if (existsSync(log))
      console.log(`trial debug.log:\n${readFileSync(log, "utf8")}`);
    else console.log("trial debug.log: none in this copy");
    // Windows lets go of a closed program's files a moment late.
    rmSync(copy, {
      recursive: true,
      force: true,
      maxRetries: 10,
      retryDelay: 200,
    });
  };
  try {
    const began = Date.now();
    cpSync(dirname(executable), copy, {
      recursive: true,
      verbatimSymlinks: true,
      mode: constants.COPYFILE_FICLONE,
    });
    const copied = Date.now();
    const browser = await type.launch({
      executablePath: join(copy, basename(executable)),
    });
    console.log(
      `trial start: copy ${copied - began} ms, launch ${Date.now() - copied} ms`,
    );
    const close = browser.close.bind(browser);
    browser.close = async (options) => {
      try {
        await close(options);
      } finally {
        remove();
      }
    };
    return browser;
  } catch (error) {
    remove();
    throw error;
  }
}
