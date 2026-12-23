// The guard of the journeys that drive a page from outside it: each test fails
// on a console error, a page error or an unhandled rejection of any page or
// frame it watched, as console-guard.ts fails a journey that runs inside one.
// Each such journey runs in light and in dark (test/themes.test.ts).
import type { Page } from "playwright";
import { afterEach } from "vitest";
import type { Engine } from "../../../test/engines.ts";
import { mayWrite } from "./console-allowed.ts";

export const schemes = ["light", "dark"] as const;

/** Every engine named, in every colour scheme. */
export function outsideRuns(
  engines: readonly Engine[],
): [Engine, (typeof schemes)[number]][] {
  return engines.flatMap((engine) =>
    schemes.map((scheme): [Engine, typeof scheme] => [engine, scheme]),
  );
}

export interface Guard {
  /** Call before the page goes anywhere. */
  readonly watch: (page: Page) => Promise<void>;
  /** What was seen and the file may not write, emptied. */
  readonly drain: () => string[];
}

export function guard(file: string): Guard {
  const seen: string[] = [];
  const drain = (): string[] =>
    seen.splice(0).filter((event) => !mayWrite(file, event));
  afterEach(() => {
    const found = drain();
    if (found.length > 0) {
      throw new Error(`a journey wrote an error:\n${found.join("\n")}`);
    }
  });
  return {
    watch: async (page) => {
      page.on("console", (m) => {
        if (m.type() === "error") seen.push(`console.error: ${m.text()}`);
      });
      page.on("pageerror", (e) => seen.push(`pageerror: ${e.message}`));
      await page.addInitScript(() => {
        window.addEventListener("unhandledrejection", (event: Event) => {
          const reason = "reason" in event ? String(event.reason) : "";
          const found = `unhandledrejection: ${reason}`;
          // Thrown again, so the page reports it as an error of its own.
          setTimeout(() => {
            throw new Error(found);
          });
        });
      });
    },
    drain,
  };
}
