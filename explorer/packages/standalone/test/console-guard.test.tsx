// The guard the journeys run under sees what it must (web.testing.10).
// Holds part of web.testing.10.
import { describe, expect, test } from "vitest";
import { allowed, drain, isJourney } from "./console-guard.ts";

describe("a journey fails on a console error or a rejection (web.testing.10)", () => {
  test("the allow list holds what it held, and only shrinks", () => {
    expect(
      allowed.map(({ pattern, files }) => [pattern.source, files]),
    ).toEqual([
      [
        '"code": "unrecognized_keys"',
        ["journey.test.tsx", "addresses.test.tsx"],
      ],
    ]);
  });

  test("allows an error only in the file it names", () => {
    const { error: report } = console;
    const planted = 'planted "code": "unrecognized_keys"';
    drain("");
    report(planted);
    expect(drain("/x/test/journey.test.tsx")).toEqual([]);
    report(planted);
    expect(drain("/x/test/here-journey.test.tsx")).toEqual([
      `console.error: ${planted}`,
    ]);
  });

  test("sees a console error and an unhandled rejection", async () => {
    drain("");
    const { error: report } = console;
    report("planted", 1);
    window.dispatchEvent(
      new PromiseRejectionEvent("unhandledrejection", {
        promise: Promise.resolve(),
        reason: "planted rejection",
      }),
    );
    await Promise.resolve();
    const found = drain("");
    expect(found).toContain("console.error: planted 1");
    expect(found).toContain("unhandledrejection: planted rejection");
  });

  test("judges the journeys", () => {
    expect(isJourney("/x/test/journey.test.tsx")).toBe(true);
    expect(isJourney("/x/test/here-journey.test.tsx")).toBe(true);
    expect(isJourney("/x/test/page.test.tsx")).toBe(false);
  });
});
