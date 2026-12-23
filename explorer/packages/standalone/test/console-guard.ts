// A setup file of the browser projects: a journey (a *journey.test.tsx file)
// fails on any console error, uncaught error or unhandled rejection that the
// list below does not allow. The list only shrinks (console-guard.test.tsx).
import { afterEach, expect } from "vitest";
import * as z from "zod";
import { allowed, mayWrite } from "./console-allowed.ts";

export { allowed };

const RejectionSchema = z.looseObject({ reason: z.unknown() });

const seen: string[] = [];

/** What was seen and `file` may not write, emptied. */
export function drain(file: string): string[] {
  return seen.splice(0).filter((event) => !mayWrite(file, event));
}

export const isJourney = (file: string): boolean =>
  /journey\.test\.tsx$/.test(file);

const { error: write } = console;
Reflect.set(console, "error", (...args: unknown[]) => {
  seen.push(`console.error: ${args.map(String).join(" ")}`);
  write(...args);
});
window.addEventListener("error", (event) => {
  seen.push(`error: ${event.message}`);
});
window.addEventListener("unhandledrejection", (event) => {
  seen.push(
    `unhandledrejection: ${String(RejectionSchema.parse(event).reason)}`,
  );
});

afterEach(() => {
  const file = expect.getState().testPath ?? "";
  const found = drain(file);
  if (found.length > 0 && isJourney(file)) {
    throw new Error(`a journey wrote an error:\n${found.join("\n")}`);
  }
});
