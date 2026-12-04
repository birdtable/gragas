// The browser engines the explorer's tests run in: both, Chromium's headless
// shell and WebKit, unless GRAGAS_BROWSER_ENGINES names fewer as a comma list.
// CI's landing job (test.yml) names chromium alone, whatever the change touches;
// the nightly long runs and the release tier name none, so they keep both. A
// name that is not an engine, or an empty list, ends the run here rather than
// testing in fewer engines than meant.
export const known = ["chromium", "webkit"] as const;
export type Engine = (typeof known)[number];

export function enginesFrom(value: string | undefined): Engine[] {
  if (value === undefined) return [...known];
  const names = value.split(",").map((s) => s.trim());
  const out: Engine[] = [];
  for (const name of names) {
    const engine = known.find((k) => k === name);
    if (engine === undefined) {
      throw new Error(
        `GRAGAS_BROWSER_ENGINES=${JSON.stringify(value)}: ${JSON.stringify(name)} is not one of ${known.join(", ")}`,
      );
    }
    if (!out.includes(engine)) out.push(engine);
  }
  return out;
}

export const engines: Engine[] = enginesFrom(
  process.env["GRAGAS_BROWSER_ENGINES"],
);
