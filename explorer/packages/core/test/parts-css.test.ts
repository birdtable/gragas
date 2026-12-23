// The hand-written stylesheets, the parts', the views' and the shell's: values
// from the tokens, logical properties, prefixed classes, no 100vh (dvh instead),
// reduced motion honoured, a 44 px target where the pointer is coarse, and one
// focus ring token, never removed without it. A part's folder has its closed
// shape. Core imports no here view.
// Holds part of web.accessibility.5 and web.layout.7.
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

// web.layout.7: the full viewport height, as a length or a class.
const fullHeight = (source: string): boolean =>
  /(?<![\w.])100vh\b|(?<![\w-])(?:min-|max-)?h-(?:screen(?![\w-])|\[[^\]]*\dvh\b)/.test(
    strip(source).replace(/(^|[^:"'`])\/\/.*$/gm, "$1"),
  );

// A fixed surface that holds nothing: it only paints over the page.
const paintOnly = [".gr-sheet-backdrop", ".gr-dialog-backdrop"];
// Each other one pads its content clear of every edge it can reach.
const unclear: Check = (css) =>
  rulesOf(css).flatMap(({ selectors, declarations }) => {
    const fixed = declarations.some(
      ([property, value]) => property === "position" && value === "fixed",
    );
    if (!fixed || selectors.every((s) => paintOnly.includes(s))) return [];
    const fromTop = declarations.some(
      ([property]) => property === "inset" || property === "inset-block-start",
    );
    const padding = declarations
      .filter(([property]) => property.startsWith("padding"))
      .map(([, value]) => value)
      .join(" ");
    return [...(fromTop ? ["top"] : []), "right", "bottom", "left"]
      .filter((edge) => !padding.includes(`env(safe-area-inset-${edge})`))
      .map((edge) => `${selectors.join(", ")}: ${edge}`);
  });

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

  const drawn = [
    ...sourceFiles(core, [".ts", ".tsx", ".html"]),
    ...sourceFiles(`${core}../standalone/src`, [".ts", ".tsx"]),
    ...["index.html", "embed.html"].map((page) =>
      fileURLToPath(new URL(`../../standalone/${page}`, import.meta.url)),
    ),
  ].filter((f) => !f.includes("node_modules") && !f.endsWith(".test.tsx"));

  it("never size by the full viewport height in a style or a class", () => {
    expect(drawn.length).toBeGreaterThan(50);
    expect(drawn.filter((f) => fullHeight(read(f)))).toEqual([]);
  });

  it.each([
    '<div style={{ minHeight: "100vh" }} />',
    '<div style="height: 100vh"></div>',
    '<div className="h-screen" />',
    '<div className="a min-h-screen" />',
    '<div className="max-h-[calc(100vh-1rem)]" />',
    '<div className="h-[50vh]" />',
  ])("fails its height plant: %s", (source) => {
    expect(fullHeight(source)).toBe(true);
  });

  it("passes the dynamic height and a name that holds the word", () => {
    expect(fullHeight('"100dvh" "h-[100dvh]" "gr-h-screens"')).toBe(false);
  });

  it("hold each fixed surface clear of the safe-area insets", () => {
    expect(every.flatMap((file) => unclear(read(file)))).toEqual([]);
  });

  it.each([
    ".a { position: fixed; inset-block-end: 0; padding: 0; }",
    ".a { position: fixed; inset: 0; padding: env(safe-area-inset-bottom); }",
  ])("fails its inset plant: %s", (css) => {
    expect(unclear(css)).not.toEqual([]);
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

// web.tokens.20, every other colour token: what each may paint. A green stays a
// success and nothing else; a mark's and an observation's colour paints itself.
// A colour token nothing here names is refused, so a new one says what it means
// first. The standings' colours are held above.
type Paints = (selector: string, property: string) => boolean;
const anywhere: Paints = () => true;
const inTone =
  (tone: string): Paints =>
  (selector) =>
    selector.includes(`[data-tone="${tone}"]`);
const meanings: Readonly<Record<string, Paints>> = {
  // the neutral inks, the grounds, a control's edge and a popup's shadow say
  // nothing by their colour, so they paint anything
  "text-ink": anywhere,
  "text-muted": anywhere,
  "text-prose": anywhere,
  "text-faint": anywhere,
  "ground-page": anywhere,
  "ground-surface": anywhere,
  "control-border": anywhere,
  "shadow-popup": anywhere,
  "text-good": inTone("success"),
  "text-attn": inTone("warning"),
  "text-note": inTone("info"),
  "text-bad": (s) =>
    inTone("error")(s, "") || s.includes('[data-part="error-frame"]'),
  "text-action": (s) =>
    /(^|\s)a($|[\s:[.])|\.gr-(button|chip-remove|tab)\b|\[data-part="link"\]/.test(
      s,
    ),
  focus: (_, property) => property.startsWith("outline"),
};
const meaningOf = (token: string): Paints | undefined => {
  const [, family, name] =
    /^(mark|observation|standing)-(.+)$/.exec(token) ?? [];
  if (family === "standing") return anywhere;
  if (family !== undefined)
    return (s) => s.includes(`[data-${family}="${name ?? ""}"]`);
  return meanings[token];
};
const notColours = /^(font|radius|size|space)-/;
const misused: Check = (css) =>
  rulesOf(css).flatMap(({ selectors, declarations }) =>
    declarations.flatMap(([property, value]) =>
      [...value.matchAll(/var\(--gr-([a-z0-9-]+)/g)].flatMap(
        ([, token = ""]) =>
          notColours.test(token)
            ? []
            : selectors
                .filter((s) => meaningOf(token)?.(s, property) !== true)
                .map((s) => `${s}: ${token}`),
      ),
    ),
  );

describe("a role token keeps its one meaning (web.tokens.20)", () => {
  const all = [
    ...every,
    ...sourceFiles(
      fileURLToPath(new URL("../../standalone/src/", import.meta.url)),
      [".css"],
    ),
  ];

  it("holds in every stylesheet", () => {
    expect(all.flatMap((file) => misused(read(file)))).toEqual([]);
  });

  it("names every colour token there is", () => {
    const tokens = read(
      fileURLToPath(
        new URL("../../tokens/src/tokens.gen.css", import.meta.url),
      ),
    );
    const names = [...tokens.matchAll(/--gr-([a-z0-9-]+):/g)]
      .map(([, token = ""]) => token)
      .filter((token) => !notColours.test(token));
    expect(names).toContain("text-good");
    expect(names.filter((token) => meaningOf(token) === undefined)).toEqual([]);
  });

  it.each([
    ".meter { color: var(--gr-text-good); }",
    '[data-tone="warning"] { color: var(--gr-text-good); }',
    ".title { color: var(--gr-text-bad); }",
    ".card { border-color: var(--gr-text-attn); }",
    ".note { color: var(--gr-text-note); }",
    "p { color: var(--gr-text-action); }",
    ".area { color: var(--gr-text-action); }",
    ".a { background: var(--gr-focus); }",
    // A name no token has, joined so that the tokens guard reads none here.
    ["a { color: var(--gr", "text", "new); }"].join("-"),
    '[data-mark="blocked"] { color: var(--gr-mark-trial); }',
    ".gap { color: var(--gr-observation-weaker); }",
  ])("fails its plant: %s", (css) => {
    expect(misused(css)).toHaveLength(1);
  });
});

// web.accessibility.14, the press: a pressed control is under the pointer, so
// with no style of its own for a press it keeps the colours hover measured
// (parts/states-contrast.test.tsx).
const pressed: Check = (css) =>
  rulesOf(css).flatMap(({ selectors }) =>
    selectors.filter((s) => /:active(?![\w-])/.test(s)),
  );

describe("a press adds no colour of its own (web.accessibility.14)", () => {
  it("holds in every stylesheet", () => {
    expect(every.flatMap((file) => pressed(read(file)))).toEqual([]);
  });

  it.each([
    ".gr-button:active { color: inherit; }",
    ".a, .b:active:hover { gap: 0; }",
  ])("fails its plant: %s", (css) => {
    expect(pressed(css)).toHaveLength(1);
  });
});
