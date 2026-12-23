// The hand-written stylesheets, the parts', the views' and the shell's: values
// from the tokens, logical properties, prefixed classes, no 100vh (dvh instead),
// reduced motion honoured, a 44 px target where the pointer is coarse, and one
// focus ring token, never removed without it. A part's folder has its closed
// shape. Core imports no here view.
import { readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { keyedFiles, read, sourceFiles } from "./guard.ts";

const core = fileURLToPath(new URL("../", import.meta.url));
const keyed = keyedFiles(`${core}parts`, [".css"]);
const sheets = [...keyed.values()];
const strip = (s: string): string => s.replace(/\/\*[\s\S]*?\*\//g, "");

const every = [
  ...sheets,
  ...keyedFiles(`${core}views`, [".css"]).values(),
  fileURLToPath(new URL("../../standalone/src/shell.css", import.meta.url)),
];

type Rule = Readonly<{ selectors: string[]; declarations: [string, string][] }>;
const rulesOf = (css: string): Rule[] =>
  [...strip(css).matchAll(/([^{};]+)\{([^{}]*)\}/g)].map(([, head, body]) => ({
    selectors: (head ?? "").split(",").map((s) => s.trim()),
    declarations: (body ?? "")
      .split(";")
      .filter((d) => d.includes(":"))
      .map((d) => [
        d.slice(0, d.indexOf(":")).trim(),
        d.slice(d.indexOf(":") + 1).trim(),
      ]),
  }));

/** A check: what is wrong with one sheet. */
type Check = (css: string) => string[];
const declared =
  (wrong: (property: string, value: string) => boolean): Check =>
  (css) =>
    rulesOf(css).flatMap((rule) =>
      rule.declarations
        .filter(([property, value]) => wrong(property, value))
        .map(([property, value]) => `${property}: ${value}`),
    );

// web.tokens.4. A value that is not a step, and why it may stand.
const allowed: Readonly<Record<string, string>> = {
  "-1px": "takes a hidden element's one pixel back out of the layout",
  "11px": "the relations graph's label, drawn in the graph's own units",
};
const scaled =
  /^(padding|margin|gap|row-gap|column-gap|font-size|border(-\w+)*-radius)/;
const offScale = declared((property, value) => {
  if (property === "font") return value !== "inherit";
  if (!scaled.test(property)) return false;
  const rest = value
    .replace(/var\(--gr-(space|radius|size)-[a-z0-9]+\)|env\([a-z-]+\)/g, "")
    .replace(/calc\(|[()+]/g, " ");
  return rest
    .split(/\s+/)
    .some((t) => !["", "0", "auto", "inherit"].includes(t) && !(t in allowed));
});

// web.tokens.5.
const rawShadow = declared((property, value) =>
  /shadow$/.test(property)
    ? !/^(none|var\(--gr-shadow-[a-z0-9-]+\))$/.test(value)
    : /drop-shadow/.test(value),
);

// web.tokens.6.
const physical = declared(
  (property, value) =>
    /^((margin|padding|border)-)?(left|right)\b|-(left|right)-radius$/.test(
      property,
    ) ||
    (/^(text-align|float|clear)$/.test(property) && /left|right/.test(value)),
);

// web.tokens.7: the ring is the token, an outline is removed only where the
// same element shows it on focus-visible, and a removal or an !important says
// why in a comment of its own rule block.
const ring = "2px solid var(--gr-focus)";
const removes = (property: string, value: string): boolean => {
  const bare = value.replace(/\s*!important$/, "");
  return property === "outline-color"
    ? bare === "transparent"
    : /^outline(-style|-width)?$/.test(property) && /^(none|0)$/.test(bare);
};
const unreasoned: Check = (css) =>
  [...css.matchAll(/\{([^{}]*)\}/g)].flatMap(([, body = ""]) =>
    /\/\*[\s\S]*?\*\//.test(body)
      ? []
      : rulesOf(`x {${body}}`).flatMap((r) =>
          r.declarations
            .filter(([p, v]) => v.includes("!important") || removes(p, v))
            .map(([p, v]) => `no reason for ${p}: ${v}`),
        ),
  );
const hiddenFocus: Check = (css) => {
  const rules = rulesOf(css);
  const ringed = new Set(
    rules
      .filter((r) =>
        r.declarations.some(([p, v]) => p === "outline" && v === ring),
      )
      .flatMap((r) => r.selectors),
  );
  return rules.flatMap((r) =>
    r.declarations
      .filter(
        ([p, v]) =>
          removes(p, v) || (/^outline(-style|-width)?$/.test(p) && v !== ring),
      )
      .flatMap(([p, v]) =>
        removes(p, v)
          ? r.selectors.filter(
              (s) => !ringed.has(`${s.replace(/:focus$/, "")}:focus-visible`),
            )
          : [`${p}: ${v}`],
      ),
  );
};

// web.tokens.13.
const unprefixed: Check = (css) =>
  rulesOf(css).flatMap((r) =>
    r.selectors.flatMap(
      (s) =>
        s.replace(/\[[^\]]*\]/g, "").match(/\.(?!gr-)[a-zA-Z_][\w-]*/g) ?? [],
    ),
  );

// web.parts.20.
const shape = [".tsx", ".css", ".stories.tsx", ".test.tsx"];
const missing = (name: string, files: readonly string[]): string[] =>
  shape.map((end) => `${name}${end}`).filter((file) => !files.includes(file));

describe("every hand-written stylesheet", () => {
  it.each<[string, Check]>([
    ["takes spacing, sizes and radii from the scales (web.tokens.4)", offScale],
    ["takes its shadows from the tokens (web.tokens.5)", rawShadow],
    ["names no left or right (web.tokens.6)", physical],
    ["never hides the focus ring (web.tokens.7)", hiddenFocus],
    ["gives a reason for each removal (web.tokens.7)", unreasoned],
    ["prefixes every class (web.tokens.13)", unprefixed],
  ])("%s", (_, check) => {
    expect(every.length).toBeGreaterThan(sheets.length);
    expect(
      every.flatMap((f) => check(read(f)).map((x) => `${f}: ${x}`)),
    ).toEqual([]);
  });

  it.each<[string, Check, string]>([
    ["a literal that repeats a step", offScale, ".gr-a { gap: 0.5rem; }"],
    ["a size of its own", offScale, ".gr-a { font-size: 12px; }"],
    ["a shadow of its own", rawShadow, ".gr-a { box-shadow: 0 0 1px red; }"],
    ["a side by name", physical, ".gr-a { margin-left: 0; }"],
    ["an outline with no ring", hiddenFocus, ".gr-a:focus { outline: none; }"],
    [
      "an outline made clear with no ring",
      hiddenFocus,
      ".gr-a:focus { outline-color: transparent; }",
    ],
    [
      "an !important with no reason",
      unreasoned,
      ".gr-a { gap: 0 !important; }",
    ],
    ["a class with no prefix", unprefixed, ".layout { margin: 0; }"],
  ])("a plant is red: %s", (_, check, css) => {
    expect(check(css)).toHaveLength(1);
  });
});

describe("a part's folder", () => {
  it("has its module, stylesheet, stories and test (web.parts.20)", () => {
    const parts = readdirSync(`${core}parts`, { withFileTypes: true }).filter(
      (e) => e.isDirectory(),
    );
    expect(parts.length).toBeGreaterThan(15);
    expect(
      parts.flatMap((e) =>
        missing(e.name, readdirSync(`${core}parts/${e.name}`)),
      ),
    ).toEqual([]);
  });

  it("a folder with no stories is red", () => {
    expect(missing("a", ["a.tsx", "a.css", "a.test.tsx"])).toEqual([
      "a.stories.tsx",
    ]);
  });
});

describe("the parts' stylesheets", () => {
  it("hold a sheet for every part and the shared ones", () => {
    expect(sheets.length).toBeGreaterThanOrEqual(19);
  });

  // The element adopts views/styles.ts into its shadow root, so a sheet left
  // out of that list draws nothing there.
  const views = keyedFiles(`${core}views`, [".css"]);
  const unlisted = (styles: string): string[] => [
    ...[...keyed.keys()].filter(
      (key) => !styles.includes(`"../parts/${key}?inline"`),
    ),
    ...[...views.keys()].filter((key) => !styles.includes(`"./${key}?inline"`)),
  ];
  // No view draws the palette, and page.css styles a harness's body.
  const elsewhere = ["command-palette/command-palette.css", "page.css"];

  it("all reach a shadow root, but the palette's and the harness page's", () => {
    expect(views.size).toBeGreaterThanOrEqual(11);
    expect(unlisted(read(`${core}views/styles.ts`))).toEqual(elsewhere);
  });

  it("a view's sheet left out of the list is red", () => {
    const styles = read(`${core}views/styles.ts`).replace(
      '"./health/health.css?inline"',
      '""',
    );
    expect(unlisted(styles)).toEqual([...elsewhere, "health/health.css"]);
  });

  it("never size by 100vh, in any sheet", () => {
    expect(every.filter((f) => /\b100vh\b/.test(strip(read(f))))).toEqual([]);
  });

  it("honour reduced motion and the coarse pointer in the shared sheet", () => {
    const base = strip(read(`${core}parts/base.css`));
    expect(base).toMatch(/prefers-reduced-motion:\s*reduce/);
    expect(base).toMatch(/pointer:\s*coarse/);
    expect(base).toMatch(/44px/);
  });

  it("restate no focus ring outside the shared sheet", () => {
    const outside = [...keyed]
      .filter(([key]) => key !== "base.css")
      .filter(([, f]) => /:focus-visible/.test(strip(read(f))));
    expect(outside).toEqual([]);
  });
});

describe("core", () => {
  it("imports no here view", () => {
    const code = sourceFiles(core, [".ts", ".tsx"]).filter(
      (f) => !f.includes("node_modules"),
    );
    expect(
      code.filter((f) => /standalone\/here|views\/here/.test(read(f))),
    ).toEqual([]);
  });
});

// web.tokens.20, the standings' colours: a standing's colour paints only what
// a selector marks with that role, so it cannot come to mean another thing.
const borrowed: Check = (css) =>
  rulesOf(css).flatMap(({ selectors, declarations }) =>
    declarations.flatMap(([, value]) =>
      [...value.matchAll(/--gr-standing-([a-z]+)/g)].flatMap(([token, role]) =>
        selectors
          .filter((s) => !s.includes(`[data-role="${role ?? ""}"]`))
          .map((s) => `${s}: ${token}`),
      ),
    ),
  );

describe("a standing's colour keeps its one meaning (web.tokens.20)", () => {
  it("holds in every stylesheet", () => {
    expect(every.flatMap((file) => borrowed(read(file)))).toEqual([]);
  });

  it.each([
    ".meter { accent-color: var(--gr-standing-green); }",
    '.meter[data-role="blue"] { color: var(--gr-standing-green); }',
    '[data-role="green"], .x { color: var(--gr-standing-green); }',
  ])("fails its plant: %s", (css) => {
    expect(borrowed(css)).toHaveLength(1);
  });
});
