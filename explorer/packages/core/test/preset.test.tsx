// The browser every test and every picture of a failure is drawn in
// (web.testing.4): one locale, one zone and a scale of one, as the config sets.
import { expect, test } from "vitest";

test("the browser holds the config's locale, zone and scale", () => {
  expect(navigator.language).toBe("en-GB");
  expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe("UTC");
  expect(window.devicePixelRatio).toBe(1);
});
