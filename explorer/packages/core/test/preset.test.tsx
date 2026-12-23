// The browser every test and every picture of a failure is drawn in
// (web.testing.4): one locale, one zone and a scale of one, as the config sets,
// and the clock, stillness and fonts of standalone/test/preset-setup.ts.
import { expect, test } from "vitest";

test("the browser holds the config's locale, zone and scale", () => {
  expect(navigator.language).toBe("en-GB");
  expect(new Intl.DateTimeFormat().resolvedOptions().timeZone).toBe("UTC");
  expect(window.devicePixelRatio).toBe(1);
});

test("the clock is the setup's, and runs", async () => {
  const start = Date.now();
  expect(new Date(start).toISOString().slice(0, 10)).toBe("2027-01-01");
  await expect.poll(() => Date.now()).toBeGreaterThan(start);
});

test("no motion is asked for", () => {
  expect(matchMedia("(prefers-reduced-motion: reduce)").matches).toBe(true);
});

test("the product's fonts are loaded", () => {
  const loaded = [...document.fonts]
    .filter((face) => face.status === "loaded")
    .map((face) => `${face.family.replaceAll('"', "")} ${face.weight}`);
  expect(loaded).toEqual(
    expect.arrayContaining([
      "IBM Plex Sans 400",
      "IBM Plex Sans 500",
      "IBM Plex Sans 600",
      "IBM Plex Mono 400",
      "IBM Plex Mono 500",
    ]),
  );
});
