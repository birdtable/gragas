// Holds part of web.delivery.5.
// explorer/signed.json lists every surface of the explorer, each signed (by
// whom, on which day, at which commit) or not signed yet. A surface is a
// route's file, a page's HTML, or the component another program shows the
// explorer by. A surface the record lacks and a row for one that is gone are
// each red; a surface not signed is not, and is counted. The record is read as
// the rule's own checker reads it: a list `signed` of rows with `surface`,
// `by` and `date`. No test can tell who signed.
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it, onTestFinished } from "vitest";
import * as z from "zod";
import { found } from "./subject.js";

const repo = fileURLToPath(new URL("../../", import.meta.url));
const packages = "explorer/packages";

const RowSchema = z
  .object({
    surface: z.string().min(1),
    by: z.string().min(1).nullable(),
    date: z.iso.date().nullable(),
    commit: z
      .string()
      .regex(/^[0-9a-f]{40}$/)
      .nullable(),
  })
  .strict();
const RecordSchema = z.object({ signed: z.array(RowSchema) }).strict();
type Row = z.output<typeof RowSchema>;

/** The names in a folder of the repository, at any depth when asked, with "/"
 * between their parts; none where it is not there. */
type Folder = (path: string, deep?: boolean) => readonly string[];

const entries = (dir: string, deep: boolean): string[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) => [
    entry.name,
    ...(deep && entry.isDirectory()
      ? entries(`${dir}/${entry.name}`, deep).map((n) => `${entry.name}/${n}`)
      : []),
  ]);

const reader =
  (root: string): Folder =>
  (path, deep = false) => {
    try {
      return entries(`${root}${path}`, deep).sort();
    } catch (error) {
      if (z.object({ code: z.literal("ENOENT") }).safeParse(error).success)
        return [];
      throw error;
    }
  };

const fromTree = reader(repo);

/** Every surface the tree has. The bare route only redirects and draws nothing. */
function surfaces(folder: Folder): string[] {
  const under = (dir: string, name: RegExp, deep = false): string[] =>
    folder(dir, deep)
      .filter((file) => name.test(file))
      .map((file) => `${dir}/${file}`);
  const routes = `${packages}/standalone/src/routes`;
  return [
    ...found(under(routes, /\.tsx$/, true), "routes").filter(
      (file) => file !== `${routes}/index.tsx`,
    ),
    ...found(under(`${packages}/standalone`, /\.html$/), "pages"),
    ...found(
      folder(packages).flatMap((name) =>
        under(`${packages}/${name}/src`, /explorer\.tsx$/, true),
      ),
      "components another program shows",
    ),
  ];
}

/** What the record does not hold of the surfaces, in plain words. */
function unrecorded(rows: readonly Row[], have: readonly string[]): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const row of rows) {
    if (seen.has(row.surface)) out.push(`${row.surface}: listed twice`);
    seen.add(row.surface);
    if (!have.includes(row.surface))
      out.push(`${row.surface}: recorded, and no such surface`);
    const given = [row.by, row.date, row.commit].filter((v) => v !== null);
    if (given.length !== 0 && given.length !== 3)
      out.push(`${row.surface}: signed in part: by, date and commit, or none`);
  }
  for (const surface of have) {
    if (!seen.has(surface)) out.push(`${surface}: not in the record`);
  }
  return out;
}

const recorded = RecordSchema.parse(
  JSON.parse(readFileSync(`${repo}explorer/signed.json`, "utf8")),
).signed;

describe("explorer/signed.json (web.delivery.5)", () => {
  const unsigned = recorded.filter((row) => row.by === null).length;

  it("holds every surface and no other, and says how many are not signed", () => {
    // written, not a title: a run of many files prints no passing test's name
    process.stdout.write(
      `explorer/signed.json: ${String(unsigned)} of ${String(recorded.length)} surfaces not signed\n`,
    );
    expect(unrecorded(recorded, surfaces(fromTree))).toEqual([]);
  });
});

describe("plants", () => {
  const row = (surface: string, extra: Partial<Row> = {}): Row => ({
    surface,
    by: null,
    date: null,
    commit: null,
    ...extra,
  });

  it("a surface the record lacks is red", () => {
    expect(unrecorded([row("a.tsx")], ["a.tsx", "b.tsx"])).toEqual([
      "b.tsx: not in the record",
    ]);
  });

  it("a row for a surface that is gone is red", () => {
    expect(unrecorded([row("a.tsx"), row("gone.tsx")], ["a.tsx"])).toEqual([
      "gone.tsx: recorded, and no such surface",
    ]);
  });

  it("a surface listed twice is red", () => {
    expect(unrecorded([row("a.tsx"), row("a.tsx")], ["a.tsx"])).toEqual([
      "a.tsx: listed twice",
    ]);
  });

  it("a row signed in part is red", () => {
    expect(
      unrecorded([row("a.tsx", { by: "someone" })], ["a.tsx"]),
    ).toHaveLength(1);
  });

  it("a new route, page and component are each surfaces, in a folder too", () => {
    const root = `${mkdtempSync(`${tmpdir()}/surfaces-`)}/`;
    onTestFinished(() => {
      rmSync(root, { recursive: true, force: true });
    });
    const routes = `${packages}/standalone/src/routes`;
    const surfaced = [
      `${routes}/new.tsx`,
      `${routes}/reports/index.tsx`,
      `${packages}/standalone/new.html`,
      `${packages}/plugin-new/src/deep/new-explorer.tsx`,
    ];
    const others = [
      `${routes}/index.tsx`,
      `${packages}/standalone/vite.config.ts`,
      `${packages}/plugin-new/src/index.ts`,
    ];
    for (const file of [...surfaced, ...others]) {
      mkdirSync(dirname(`${root}${file}`), { recursive: true });
      writeFileSync(`${root}${file}`, "");
    }
    expect(surfaces(reader(root))).toEqual(surfaced);
  });
});
