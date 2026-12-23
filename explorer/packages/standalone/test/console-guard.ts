// A setup file of the browser projects: a journey (a *journey.test.tsx file)
// fails on any console error, uncaught error or unhandled rejection that the
// list below does not allow. The list only shrinks (console-guard.test.tsx).
import { afterEach, expect } from "vitest";
import * as z from "zod";

const RejectionSchema = z.looseObject({ reason: z.unknown() });

/** What a test file may write and still pass, and which file. */
export const allowed: readonly Readonly<{
  pattern: RegExp;
  files: readonly string[];
}>[] = [
  // The files that open an address with a key no route knows: the route's
  // check throws, and React reports what its error view caught.
  {
    pattern: /"code": "unrecognized_keys"/,
    files: ["journey.test.tsx", "addresses.test.tsx"],
  },
];

const seen: string[] = [];

/** What was seen and `file` may not write, emptied. */
export function drain(file: string): string[] {
  const name = file.split(/[\\/]/).at(-1) ?? "";
  const here = allowed.filter(({ files }) => files.includes(name));
  return seen
    .splice(0)
    .filter((event) => !here.some(({ pattern }) => pattern.test(event)));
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
