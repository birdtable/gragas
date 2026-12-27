import { describe, expect, test } from "vitest";
import { closeBrowser, type Closable } from "./close-browser.ts";

function standIn(close: () => Promise<void>): Closable {
  return { close, browserType: () => ({ name: () => "chromium" }) };
}

// A clock that reads each of the given times in turn.
function clock(...times: number[]): () => number {
  return () => times.shift() ?? 0;
}

describe("closing a journey's browser", () => {
  test.each([
    [1200, "1.2"],
    [31_000, "31.0"],
  ])("a close of %i ms is written as %s s", async (took, seconds) => {
    const lines: string[] = [];
    await closeBrowser(
      standIn(() => Promise.resolve()),
      "/a/b/file-journey.test.ts",
      (line) => lines.push(line),
      clock(100, 100 + took),
    );
    expect(lines).toEqual([
      `browser close: chromium, file-journey.test.ts, ${seconds} s\n`,
    ]);
  });

  test("a close that fails is written, and still fails", async () => {
    const lines: string[] = [];
    await expect(
      closeBrowser(
        standIn(() => Promise.reject(new Error("gone"))),
        "x.test.ts",
        (line) => lines.push(line),
        clock(0, 500),
      ),
    ).rejects.toThrow("gone");
    expect(lines).toEqual(["browser close: chromium, x.test.ts, 0.5 s\n"]);
  });
});
