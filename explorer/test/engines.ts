// The browser engines the explorer's tests run in: both, Chromium's headless
// shell and WebKit, unless GRAGAS_BROWSER_ENGINES names fewer as a comma list.
// `pnpm run test:chromium` and `pnpm run test:webkit` (scripts/engine-test.ts)
// name one engine each and run every test that starts one, so a CI job runs an
// engine on its own; `pnpm run test` with the variable unset keeps both. CI's
// landing and static jobs (test.yml) name chromium alone, whatever the change
// touches; the release tier names none, so it keeps both. A name that is not an
// engine, or an empty list, ends the run here rather than testing in fewer
// engines than meant.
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

// The vitest project a browser project runs as in one engine (vitest.config.ts),
// as `vitest run --project` names it: browser-chromium, plugins-webkit.
export function project(name: string, engine: Engine): string {
  void name;
  void engine;
  return "browser";
}
