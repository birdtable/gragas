// What a journey may write and still pass, and which file. The list only
// shrinks (console-guard.test.tsx).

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

/** Whether `file` may write `event`. */
export function mayWrite(file: string, event: string): boolean {
  const name = file.split(/[\\/]/).at(-1) ?? "";
  return allowed.some(
    ({ pattern, files }) => files.includes(name) && pattern.test(event),
  );
}
