// explorer/rules.yaml holds to the rulebook and the tree: it lists every web,
// react and ts rule of the pinned rulebook release once, with the rulebook's status,
// and no other id. Each
// row has exactly one of a check, a task, a reason it has no subject here or
// the word that it is retired, and every check names a file in the repository
// or a lint rule the explorer's config turns on. No row is left 'later': a
// row the rulebook defers still names its check or its task. The check is a
// function of the list and two readers, so its plants hand it a broken list.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { ESLint } from "eslint";
import { load } from "js-yaml";
import { beforeAll, describe, expect, it } from "vitest";
import * as z from "zod";
import { types } from "./lint-types.ts";

const repo = fileURLToPath(new URL("../../", import.meta.url));
const explorer = fileURLToPath(new URL("../", import.meta.url));

const RowSchema = z
  .object({
    id: z.string().regex(/^(web|react|ts)\.[a-z-]+\.\d+$/),
    status: z.enum(["active", "proposed", "later", "retired"]),
    check: z.string().min(1).optional(),
    task: z.literal("on the private tracker").optional(),
    "not-this-product": z.string().min(10).optional(),
    // what the explorer does in the rule's place, and why; a `may` rule alone
    "done-otherwise": z.string().min(10).optional(),
    retired: z.literal("nothing owed").optional(),
  })
  .strict();
const RulesSchema = z.object({ rules: z.array(RowSchema).min(1) });
type Rules = z.output<typeof RulesSchema>;

const kinds = [
  "check",
  "task",
  "not-this-product",
  "done-otherwise",
  "retired",
] as const;

/** Whether the repository has the file, and whether the lint turns the rule on. */
interface Tree {
  readonly has: (path: string) => boolean;
  readonly lints: (rule: string) => boolean;
}

/** The rulebook's web, react and ts rules: each id with its status and strength. */
type Book = ReadonlyMap<string, { status: string; strength: string }>;

/** What in the list does not hold, in plain words; empty when all of it holds. */
export function unheld(list: Rules, tree: Tree, book: Book): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const row of list.rules) {
    if (seen.has(row.id)) out.push(`${row.id}: listed twice`);
    seen.add(row.id);
    const rule = book.get(row.id);
    if (rule === undefined) out.push(`${row.id}: not in the rulebook`);
    else if (rule.status !== row.status) {
      out.push(
        `${row.id}: status ${row.status}, the rulebook's ${rule.status}`,
      );
    }
    if (row["done-otherwise"] !== undefined && rule?.strength !== "may") {
      out.push(`${row.id}: done-otherwise is for a may rule alone`);
    }
    const given = kinds.filter((k) => row[k] !== undefined);
    if (given.length !== 1) {
      out.push(
        `${row.id}: has ${given.length === 0 ? "none" : given.join(" and ")} of ${kinds.join(", ")}`,
      );
    }
    if (row.retired !== undefined && row.status !== "retired") {
      out.push(`${row.id}: retired, but its status is ${row.status}`);
    }
    if (row.check === undefined) continue;
    // A lint rule is named eslint:<rule>, with words after a space read as a note.
    const lint = /^eslint:(\S+)/.exec(row.check);
    if (lint !== null) {
      const rule = lint[1] ?? "";
      if (!tree.lints(rule))
        out.push(`${row.id}: the lint has no rule ${rule}`);
    } else if (!tree.has(row.check)) {
      out.push(`${row.id}: no file ${row.check}`);
    }
  }
  for (const id of book.keys()) {
    if (!seen.has(id)) out.push(`${id}: in the rulebook, not listed`);
  }
  return out;
}

const listed = RulesSchema.parse(
  load(readFileSync(`${explorer}rules.yaml`, "utf8")),
);

const releasesVar = "GRAGAS_DEV_RELEASES";

/**
 * The folder the rulebook releases are placed in: `<root>.tools/releases` when
 * GRAGAS_DEV_RELEASES is unset or empty, else the folder it names, which must
 * be an absolute, clean path (a `/` is read as the separator on Windows). It
 * is never joined to the repo; the same rules as the Go side's folderOf.
 */
export function releasesFolder(set: string | undefined, root: string): string {
  if (set === undefined || set === "") return `${root}.tools/releases`;
  // Segments, with either slash a separator: a Windows path may mix them.
  const parts = (p: string): string[] => p.split(/[/\\]/);
  const given = parts(set);
  const cleaned = parts(path.normalize(set));
  const clean =
    cleaned.length === given.length && cleaned.every((p, i) => p === given[i]);
  const trailing =
    given.at(-1) === "" && given.length > parts(path.parse(set).root).length;
  if (!path.isAbsolute(set) || !clean || trailing) {
    throw new Error(
      `${releasesVar} is ${JSON.stringify(set)}, which is not an absolute, clean path: name the releases folder by its whole path, or unset it`,
    );
  }
  return set;
}

/**
 * The rulebook release the pin names, as `task tools` places it under
 * .tools/releases/<source>/<commit>/ (or the folder GRAGAS_DEV_RELEASES
 * names): its rulebook/ folder. A missing or doubled release is a red naming the task, never a skip.
 */
function placedBook(): string {
  const base = releasesFolder(process.env[releasesVar], repo);
  const dirs: string[] = [];
  if (existsSync(base)) {
    for (const entry of readdirSync(base, { withFileTypes: true })) {
      // a source's folder; beside it lie its .git repository and .lock file
      const source = entry.name;
      if (!entry.isDirectory() || source.endsWith(".git")) continue;
      for (const commit of readdirSync(`${base}/${source}`)) {
        const release = `${base}/${source}/${commit}`;
        if (existsSync(`${release}/rulebook`)) {
          dirs.push(`${release}/rulebook`);
        }
      }
    }
  }
  if (dirs.length !== 1) {
    throw new Error(
      `${String(dirs.length)} placed rulebook releases under ${base}, want one: run task tools`,
    );
  }
  return dirs[0] ?? "";
}

/** Every rule file of the release: the yaml files under a rules/ folder. */
function ruleFiles(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = `${dir}/${entry.name}`;
    if (entry.isDirectory()) out.push(...ruleFiles(path));
    else if (entry.name.endsWith(".yaml") && dir.endsWith("/rules")) {
      out.push(path);
    }
  }
  return out;
}

const RuleFileSchema = z.object({
  rules: z.array(
    z.object({ id: z.string(), status: z.string(), strength: z.string() }),
  ),
});
/** Every rule of a placed release's rulebook/ folder. */
function placedRules(book: string): z.output<typeof RuleFileSchema>["rules"] {
  return ruleFiles(book).flatMap(
    (file) => RuleFileSchema.parse(load(readFileSync(file, "utf8"))).rules,
  );
}

const rulebook: Book = new Map(
  placedRules(placedBook())
    .filter((r) => /^(web|react|ts)\./.test(r.id))
    .map((r) => [r.id, r]),
);

const eslint = new ESLint({ cwd: explorer });
let lintRules = new Set<string>();
beforeAll(async () => {
  // The rules on for a view's module: the widest set the explorer lints with.
  const config: unknown = await eslint.calculateConfigForFile(
    "packages/core/views/rules/rules.tsx",
  );
  const rules = z
    .object({ rules: z.record(z.string(), z.unknown()) })
    .parse(config).rules;
  lintRules = new Set(
    Object.entries(rules)
      .filter(([, entry]) => {
        const level = Array.isArray(entry) ? entry[0] : entry;
        return level !== "off" && level !== 0;
      })
      .map(([name]) => name),
  );
});

const fromTree: Tree = {
  has: (path) => existsSync(`${repo}${path}`),
  // A plugin's name alone holds when the config turns on any of its rules.
  lints: (rule) =>
    lintRules.has(rule) ||
    [...lintRules].some((on) => on.startsWith(`${rule}/`)),
};

// web.parts.3: every web rule is a lint rule, a test or a stated reason. This
// file is the list; above, a row has one of a check, a task or a reason. Here a
// task says why in a comment, and a check's file names the row it holds. Both
// lists of what does not yet are exact, so they only shrink.
const unexplained = (text: string): string[] =>
  text
    .split(/^ {2}- id: /m)
    .slice(1)
    .filter(
      (row) =>
        row.startsWith("web.") &&
        /^ {4}task:/m.test(row) &&
        !/^ {4}#/m.test(row),
    )
    .map((row) => row.slice(0, row.indexOf("\n")));

const unnamed = (list: Rules, read: (file: string) => string): string[] =>
  list.rules.flatMap(({ id, check }) => {
    if (!id.startsWith("web.") || check === undefined) return [];
    if (check.startsWith("eslint:")) return [];
    const named = new RegExp(`${id.replaceAll(".", "[.]")}(?![0-9])`);
    return named.test(read(check)) ? [] : [`${id}: ${check}`];
  });

/** Rows whose file says it holds them whole where the row names an open
 * demand, or in part where the row names none. */
const atOdds = (yaml: string, read: (file: string) => string): string[] =>
  yaml.split(/\n(?= {2}- id: )/).flatMap((block) => {
    const id = /- id: (web\.\S+)/.exec(block)?.[1];
    const check = /^ {4}check: ([^\s"]+)$/m.exec(block)?.[1];
    if (id === undefined || check === undefined) return [];
    if (check.startsWith("eslint:")) return [];
    const text = read(check).replaceAll(/\n\s*(?:\/\/|#) ?/g, " ");
    const holds =
      /Holds (part of )?(web\.[a-z]+\.\d+(?:(?:, | and )web\.[a-z]+\.\d+)*)\./g;
    return [...text.matchAll(holds)]
      .filter(([, , ids]) =>
        String(ids)
          .split(/, | and /)
          .includes(id),
      )
      .filter(([, part]) => (part !== undefined) !== /Not held:/.test(block))
      .map(() => id);
  });

describe("every web rule is checked or says why not (web.parts.3)", () => {
  it("says part where the row names what nothing holds", () => {
    expect(
      atOdds(readFileSync(`${explorer}rules.yaml`, "utf8"), (file) =>
        readFileSync(`${repo}${file}`, "utf8"),
      ),
    ).toEqual([]);
  });

  it.each([
    ["// Holds web.a.1.", "    # Not held: the rest.\n"],
    ["// Holds part of\n// web.a.1.", ""],
  ])("fails %j against its row", (file, reason) => {
    const row = `  - id: web.a.1\n${reason}    check: a.test.ts\n`;
    expect(atOdds(row, () => file)).toEqual(["web.a.1"]);
  });

  it("has a reason in each task row", () => {
    expect(unexplained(readFileSync(`${explorer}rules.yaml`, "utf8"))).toEqual(
      [],
    );
  });

  it("names the row in each check's file", () => {
    expect(
      unnamed(listed, (file) => readFileSync(`${repo}${file}`, "utf8")),
    ).toEqual([]);
  });

  it("fails a task with no reason", () => {
    const plant = `rules:
  - id: web.a.1
    status: proposed
    # Why.
    task: on the private tracker
  - id: web.a.2
    status: proposed
    task: on the private tracker
`;
    expect(unexplained(plant)).toEqual(["web.a.2"]);
  });

  it("fails a check whose file names another row", () => {
    const row = {
      id: "web.a.1",
      status: "proposed",
      check: "a.test.ts",
    } as const;
    expect(unnamed({ rules: [row] }, () => "// web.a.12")).toEqual([
      "web.a.1: a.test.ts",
    ]);
    expect(unnamed({ rules: [row] }, () => "// web.a.1: holds")).toEqual([]);
  });
});

describe("explorer/rules.yaml", () => {
  it("holds to the rulebook and the tree: every rule once, its status, one kind a row, every check there", () => {
    expect(unheld(listed, fromTree, rulebook)).toEqual([]);
  });

  it("leaves no row 'later' without its check or task", () => {
    const later = listed.rules.filter((r) => r.status === "later");
    for (const row of later) {
      expect([row.id, row.check ?? row.task]).not.toEqual([row.id, undefined]);
    }
  });
});

// ts.lint-config.4's control: edit-lint.test.ts finds no types in the edit
// config, and the same function finds them here.
describe("the whole lint's config", () => {
  it("would see the types the whole lint reads", async () => {
    const typed = await types(eslint, "packages/core/data/load.ts");
    expect(typed.parsed).toBe(true);
    expect(typed.rules).toContain("@typescript-eslint/no-floating-promises");
  });
});

describe("plants", () => {
  const tree: Tree = {
    has: (path) => path === "here.ts",
    lints: (rule) => rule === "no-console",
  };
  const as = (
    status: string,
    strength = "must",
  ): { status: string; strength: string } => ({ status, strength });
  const book: Book = new Map([["web.states.1", as("active")]]);
  const row = (extra: Record<string, string>): Rules => ({
    rules: [{ id: "web.states.1", status: "active", ...extra }],
  });

  it("a check that names no file fails the list", () => {
    expect(unheld(row({ check: "gone.ts" }), tree, book)).toEqual([
      "web.states.1: no file gone.ts",
    ]);
  });

  it("a check that names a lint rule the config lacks fails the list", () => {
    expect(unheld(row({ check: "eslint:no-alert" }), tree, book)).toEqual([
      "web.states.1: the lint has no rule no-alert",
    ]);
  });

  it("a row with no kind fails the list", () => {
    expect(unheld(row({}), tree, book)).toEqual([
      "web.states.1: has none of check, task, not-this-product, done-otherwise, retired",
    ]);
  });

  it("a row with two kinds fails the list", () => {
    expect(
      unheld(
        row({ check: "here.ts", task: "on the private tracker" }),
        tree,
        book,
      ),
    ).toHaveLength(1);
  });

  it("an id listed twice fails the list", () => {
    const twice: Rules = {
      rules: [
        { id: "web.states.1", status: "active", check: "here.ts" },
        { id: "web.states.1", status: "active", check: "here.ts" },
      ],
    };
    expect(unheld(twice, tree, book)).toEqual(["web.states.1: listed twice"]);
  });

  it("a rule the rulebook has and the list lacks fails the list", () => {
    const more: Book = new Map([...book, ["web.states.2", as("proposed")]]);
    expect(unheld(row({ check: "here.ts" }), tree, more)).toEqual([
      "web.states.2: in the rulebook, not listed",
    ]);
  });

  it("a status other than the rulebook's fails the list", () => {
    const later: Book = new Map([["web.states.1", as("later")]]);
    expect(unheld(row({ check: "here.ts" }), tree, later)).toEqual([
      "web.states.1: status active, the rulebook's later",
    ]);
  });

  it("an id the rulebook does not have fails the list", () => {
    expect(unheld(row({ check: "here.ts" }), tree, new Map())).toEqual([
      "web.states.1: not in the rulebook",
    ]);
  });

  it("a row that says retired of a live rule fails the list", () => {
    expect(unheld(row({ retired: "nothing owed" }), tree, book)).toEqual([
      "web.states.1: retired, but its status is active",
    ]);
  });

  it("done-otherwise on a rule that is not may fails the list", () => {
    const other = row({ "done-otherwise": "another way, and why" });
    for (const strength of ["must", "should"]) {
      const at: Book = new Map([["web.states.1", as("active", strength)]]);
      expect(unheld(other, tree, at)).toEqual([
        "web.states.1: done-otherwise is for a may rule alone",
      ]);
    }
    const may: Book = new Map([["web.states.1", as("active", "may")]]);
    expect(unheld(other, tree, may)).toEqual([]);
  });

  it("passes rows the tree holds (the control for the plants above)", () => {
    expect(unheld(row({ check: "here.ts" }), tree, book)).toEqual([]);
    expect(unheld(row({ check: "eslint:no-console" }), tree, book)).toEqual([]);
  });
});

describe("the releases folder", () => {
  const root = "/work/repo/";
  const whole = path.resolve("placed-releases");

  it("is .tools/releases of the repo when the variable is unset", () => {
    expect(releasesFolder(undefined, root)).toBe("/work/repo/.tools/releases");
  });

  it("is .tools/releases of the repo when the variable is empty", () => {
    expect(releasesFolder("", root)).toBe("/work/repo/.tools/releases");
  });

  it("is the folder an absolute, clean path names, never joined to the repo", () => {
    expect(releasesFolder(whole, root)).toBe(whole);
  });

  it("refuses a relative path, naming the variable and the value", () => {
    expect(() => releasesFolder("releases", root)).toThrow(
      /GRAGAS_DEV_RELEASES is "releases"/,
    );
  });

  it("refuses an absolute path that is not clean", () => {
    for (const set of [
      `${whole}/../other`,
      `${whole}/./x`,
      `${whole}//x`,
      `${whole}/`,
    ]) {
      expect(() => releasesFolder(set, root)).toThrow(/GRAGAS_DEV_RELEASES is/);
    }
  });
});
