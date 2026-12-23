// A setup file of the touch project: a file fails where Chromium does not see a
// coarse pointer, so the project cannot judge at the mouse's floor unnoticed.
// The other engine is judged at the floor of the pointer it reports.
import { beforeAll } from "vitest";

beforeAll(() => {
  const chromium = navigator.userAgent.includes("Chrome/");
  if (chromium && !window.matchMedia("(pointer: coarse)").matches) {
    throw new Error(
      "this file is of the touch project, and the pointer is fine",
    );
  }
});
