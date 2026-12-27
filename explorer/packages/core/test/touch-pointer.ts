// A setup file of the touch project: a file fails where Chromium does not see a
// coarse pointer, so the project cannot judge at the mouse's floor unnoticed.
// The other engine is judged at the floor of the pointer it reports. Chromium
// has lost the emulation partway through a run, for a cause that is not known,
// so it is set again before each file (touchAgain, vitest.config.ts).
import { beforeAll, expect } from "vitest";
import { commands } from "vitest/browser";

beforeAll(async () => {
  await commands.touchAgain();
  const chromium = navigator.userAgent.includes("Chrome/");
  if (chromium && !window.matchMedia("(pointer: coarse)").matches) {
    throw new Error(
      `${expect.getState().testPath ?? "this file"} is of the touch project, and the pointer is fine (maxTouchPoints ${String(navigator.maxTouchPoints)})`,
    );
  }
});
