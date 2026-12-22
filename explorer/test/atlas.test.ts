// explorer/conformance/atlas.json says, by hand, what each view of the explorer
// shows and what it cannot: each line names the sentence of the spec it comes
// from. This holds it to the tree. Its views and routes are the standalone
// route tree's, and each view's packagings are those whose own list names it:
// the standalone's and the iframe's composition files and the element's view
// names, which both plugins mount. A cell nothing can test yet says what it
// waits for, and those are counted against a number that only falls. A view's
// data cell lists the row sets it draws and their columns: here they are held
// to the page's row schema, and in cmd/gragas to what the page queries return.
// A plugin
// named ready-only walks each view's own lines and none of every view's: it is
// a mount of the element, which walks every cell.
import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { known } from "./engines.ts";
import { RowsDocument } from "../packages/core/data/rows.gen.ts";
import { viewIds as elementViews } from "../packages/element/src/view-ids.ts";

const read = (file: string): string =>
  readFileSync(new URL(`../${file}`, import.meta.url), "utf8");

/** The cells that wait. Lower it when one stops waiting; never raise it. */
const WAITING = 6;

const packagings = [
  "standalone",
  "iframe",
  "element",
  "plugin-docs",
  "plugin-portal",
] as const;
type Packaging = (typeof packagings)[number];

const LineSchema = z.strictObject({
  id: z.string().regex(/^[a-z0-9-]+$/),
  says: z.string().min(5),
  spec: z.string().min(10),
  waits: z.string().min(10).optional(),
});
const ViewSchema = z.strictObject({
  view: z.string(),
  route: z.string(),
  also: z.array(z.string()).optional(),
  packagings: z.array(z.enum(packagings)).min(1),
  shows: z.array(LineSchema).min(1),
  cannot: z.array(LineSchema),
  // The pages the docs command writes for the view, with the lines it can't
  // show there, or that it writes none. cmd/gragas holds these to the command.
  markdown: z.union([
    z.strictObject({
      pages: z.array(z.string().min(1)).min(1),
      cant: z.record(z.string(), z.string().min(10)).optional(),
    }),
    z.strictObject({ none: z.string().min(10) }),
  ]),
  data: z.record(z.string(), z.array(z.string()).min(1)),
});
const AtlasSchema = z.strictObject({
  // What every sweep draws each view at (web.testing.6).
  widths: z.array(z.int().positive()).min(1),
  schemes: z.array(z.string()).min(1),
  engines: z.array(z.string()).min(1),
  readyOnly: z.array(z.enum(["plugin-docs", "plugin-portal"])),
  every: z.strictObject({
    shows: z.array(LineSchema),
    cannot: z.array(LineSchema),
  }),
  views: z.array(ViewSchema),
});
type Atlas = z.infer<typeof AtlasSchema>;

interface Tree {
  readonly routes: readonly string[];
  readonly lists: Readonly<Record<Packaging, readonly string[]>>;
  readonly spec: string;
  /** The columns of each row set, as the page's schema has them. */
  readonly columns: ReadonlyMap<string, readonly string[]>;
}

/** The views a composition file composes: its manifests' keys, and here. */
function composed(file: string): string[] {
  const source = read(`packages/standalone/src/${file}`);
  const [, rows = ""] =
    /export const manifests = \{\n([\s\S]*?)\n\} as const/.exec(source) ?? [];
  const views = [...rows.matchAll(/^ {2}([a-z]+)[:,]/gm)].map(
    (m) => m[1] ?? "",
  );
  // The iframe's here is the page that says the view is not in it.
  return /defineView\(\{[^}]*Page: HerePage,/.test(source)
    ? [...views, "here"]
    : views;
}

/** The element's views, where the plugin mounts the element. */
function mounted(file: string): readonly string[] {
  return /import \{ Hosted \} from "@gragas\/element";/.test(read(file))
    ? elementViews
    : [];
}

function tree(): Tree {
  const generated = read("packages/standalone/src/routeTree.gen.ts");
  return {
    routes: [
      ...new Set(
        [...generated.matchAll(/fullPath: "([^"]*)"/g)].map((m) => m[1] ?? ""),
      ),
    ],
    lists: {
      standalone: composed("compose.ts"),
      iframe: composed("compose-embed.ts"),
      element: elementViews,
      "plugin-docs": mounted("packages/plugin-docs/src/docs-explorer.tsx"),
      "plugin-portal": mounted(
        "packages/plugin-portal/src/portal-explorer.tsx",
      ),
    },
    spec: read("../docs/spec.md"),
    columns: new Map(
      Object.entries(RowsDocument.shape.rows.shape).map(([set, rows]) => [
        set,
        Object.keys(rows.element.shape),
      ]),
    ),
  };
}

const lines = (atlas: Atlas): Atlas["every"]["shows"] =>
  [atlas.every, ...atlas.views].flatMap((v) => [...v.shows, ...v.cannot]);

const waiting = (atlas: Atlas): number =>
  lines(atlas).filter((l) => l.waits !== undefined).length;

/** What one side holds and the other lacks, named. */
function differ(
  what: string,
  atlas: readonly string[],
  other: readonly string[],
): string[] {
  return [
    ...atlas
      .filter((x) => !other.includes(x))
      .map((x) => `${what}: the atlas alone has ${x}`),
    ...other
      .filter((x) => !atlas.includes(x))
      .map((x) => `${what}: the atlas lacks ${x}`),
  ];
}

function faults(atlas: Atlas, from: Tree): string[] {
  const found = differ(
    "routes",
    atlas.views.flatMap((v) => [v.route, ...(v.also ?? [])]),
    from.routes,
  );
  for (const packaging of packagings) {
    const here = atlas.views.filter((v) => v.packagings.includes(packaging));
    found.push(
      ...differ(
        packaging,
        here.map((v) => v.view),
        from.lists[packaging],
      ),
    );
  }
  for (const line of lines(atlas)) {
    if (!from.spec.includes(line.spec)) {
      found.push(`${line.id}: the spec has no "${line.spec}"`);
    }
  }
  for (const v of [atlas.every, ...atlas.views]) {
    const ids = [...v.shows, ...v.cannot].map((l) => l.id);
    found.push(
      ...ids
        .filter((id, i) => ids.indexOf(id) !== i)
        .map((id) => `two lines are ${id}`),
    );
  }
  for (const v of atlas.views) {
    for (const [set, listed] of Object.entries(v.data)) {
      found.push(
        ...listed
          .filter((column) => !from.columns.get(set)?.includes(column))
          .map((column) => `${v.view}: the rows have no ${set}.${column}`),
      );
    }
  }
  return found;
}

const atlas = AtlasSchema.parse(JSON.parse(read("conformance/atlas.json")));
const real = tree();

/** What the parameters and the sweeps that read them disagree on. */
function parameters(
  atlas: Pick<Atlas, "schemes" | "engines">,
  themes: string,
  sweeps: ReadonlyMap<string, string>,
): string[] {
  const [, listed = ""] =
    /export const themes = \[([^\]]*)\]/.exec(themes) ?? [];
  const drawn = [...listed.matchAll(/"([a-z]+)"/g)].map((m) => m[1] ?? "");
  return [
    ...differ("schemes", atlas.schemes, drawn),
    ...differ("engines", atlas.engines, known),
    ...[...sweeps].flatMap(([file, text]) => [
      ...["widths", "schemes"]
        .filter((list) => !text.includes(`atlas.${list}`))
        .map((list) => `${file} does not read the atlas's ${list}`),
      ...(/\[\s*(1440|390)\s*[,\]]/.test(text)
        ? [`${file} lists widths of its own`]
        : []),
    ]),
  ];
}

const sweeps = new Map(
  readdirSync(new URL("../packages/standalone/test/", import.meta.url))
    .filter((f) => f.endsWith("-sweep.test.tsx"))
    .map((f) => [f, read(`packages/standalone/test/${f}`)]),
);

describe("the sweeps' parameters", () => {
  const themes = read("packages/core/test/render.tsx");

  it("are the atlas's", () => {
    expect([...sweeps.keys()].sort()).toEqual([
      "axe-sweep.test.tsx",
      "keyboard-sweep.test.tsx",
    ]);
    expect(parameters(atlas, themes, sweeps)).toEqual([]);
  });

  it("fail a sweep that keeps its own, and a list the atlas lacks", () => {
    const own = new Map([["a-sweep", "const widths = [1440, 390];"]]);
    expect(
      parameters({ schemes: ["light"], engines: [...known] }, themes, own),
    ).toEqual([
      "schemes: the atlas lacks dark",
      "a-sweep does not read the atlas's widths",
      "a-sweep does not read the atlas's schemes",
      "a-sweep lists widths of its own",
    ]);
  });
});

describe("the atlas", () => {
  it("has the route tree's views, each in the packagings that list it", () => {
    expect(faults(atlas, real)).toEqual([]);
  });

  it("reads twelve views for the standalone and eleven for the rest", () => {
    expect(packagings.map((p) => real.lists[p].length)).toEqual([
      12, 11, 11, 11, 11,
    ]);
  });

  it("has as many waiting cells as the number says", () => {
    expect(waiting(atlas)).toBe(WAITING);
  });

  it("lets a plugin alone walk its ready cells and no more", () => {
    const planted = { ...atlas, readyOnly: ["element"] };
    expect(AtlasSchema.safeParse(planted).success).toBe(false);
  });

  const [first, ...others] = atlas.views;
  if (first === undefined) throw new Error("the atlas has no view");
  const line = { id: "planted", says: "A planted line", spec: "no such words" };
  it.each<[string, Atlas, Tree, string]>([
    [
      "a view left out",
      { ...atlas, views: others },
      real,
      "standalone: the atlas lacks rules",
    ],
    [
      "a route the tree lacks",
      { ...atlas, views: [{ ...first, route: "/nowhere" }, ...others] },
      real,
      "routes: the atlas alone has /nowhere",
    ],
    [
      "a packaging that does not list the view",
      atlas,
      { ...real, lists: { ...real.lists, iframe: [] } },
      "iframe: the atlas alone has rules",
    ],
    [
      "a list with a view the atlas leaves out",
      atlas,
      {
        ...real,
        lists: { ...real.lists, element: [...elementViews, "here"] },
      },
      "element: the atlas lacks here",
    ],
    [
      "a sentence the spec does not hold",
      { ...atlas, every: { shows: [line], cannot: [] } },
      real,
      'planted: the spec has no "no such words"',
    ],
    [
      "a column the rows lack",
      {
        ...atlas,
        views: [{ ...first, data: { rules: ["planted"] } }, ...others],
      },
      real,
      "rules: the rows have no rules.planted",
    ],
    [
      "two lines under one id",
      {
        ...atlas,
        views: [
          { ...first, cannot: [...first.cannot, ...first.shows] },
          ...others,
        ],
      },
      real,
      "two lines are live-counts",
    ],
  ])("goes red for %s", (_, planted, from, fault) => {
    expect(faults(planted, from)).toContain(fault);
  });
});
