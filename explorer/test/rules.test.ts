// explorer/rules.yaml holds to the tree: every rule id is listed once, each
// row has exactly one of a check, a task, a reason it has no subject here or
// the word that it is retired, and every check names a file in the repository
// or a lint rule the explorer's config turns on. No row is left 'later': a
// row the rulebook defers still names its check or its task. The check is a
// function of the list and two readers, so its plants hand it a broken list.
import { existsSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { ESLint } from "eslint";
import { load } from "js-yaml";
import { beforeAll, describe, expect, it } from "vitest";
import * as z from "zod";

const repo = fileURLToPath(new URL("../../", import.meta.url));
const explorer = fileURLToPath(new URL("../", import.meta.url));

const RowSchema = z
  .object({
    id: z.string().regex(/^(web|react|ts)\.[a-z-]+\.\d+$/),
    status: z.enum(["active", "proposed", "later", "retired"]),
    check: z.string().min(1).optional(),
    task: z.literal("on the private tracker").optional(),
    "not-this-product": z.string().min(10).optional(),
    retired: z.literal("nothing owed").optional(),
  })
  .strict();
const RulesSchema = z.object({ rules: z.array(RowSchema).min(1) });
type Rules = z.output<typeof RulesSchema>;

const kinds = ["check", "task", "not-this-product", "retired"] as const;

/** Whether the repository has the file, and whether the lint turns the rule on. */
interface Tree {
  readonly has: (path: string) => boolean;
  readonly lints: (rule: string) => boolean;
}

/** What in the list does not hold, in plain words; empty when all of it holds. */
export function unheld(list: Rules, tree: Tree): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const row of list.rules) {
    if (seen.has(row.id)) out.push(`${row.id}: listed twice`);
    seen.add(row.id);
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
  return out;
}

const listed = RulesSchema.parse(
  load(readFileSync(`${explorer}rules.yaml`, "utf8")),
);

let lintRules = new Set<string>();
beforeAll(async () => {
  // The rules on for a view's module: the widest set the explorer lints with.
  const config: unknown = await new ESLint({
    cwd: explorer,
  }).calculateConfigForFile("packages/core/views/rules/rules.tsx");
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
  lints: (rule) => rule === "jsx-a11y" || lintRules.has(rule),
};

describe("explorer/rules.yaml", () => {
  it("holds to the tree: one row an id, one kind a row, every check there", () => {
    expect(unheld(listed, fromTree)).toEqual([]);
  });

  it("leaves no row 'later' without its check or task", () => {
    const later = listed.rules.filter((r) => r.status === "later");
    for (const row of later) {
      expect([row.id, row.check ?? row.task]).not.toEqual([row.id, undefined]);
    }
  });
});

describe("plants", () => {
  const tree: Tree = {
    has: (path) => path === "here.ts",
    lints: (rule) => rule === "no-console",
  };
  const row = (extra: Record<string, string>): Rules => ({
    rules: [{ id: "web.states.1", status: "active", ...extra }],
  });

  it("a check that names no file fails the list", () => {
    expect(unheld(row({ check: "gone.ts" }), tree)).toEqual([
      "web.states.1: no file gone.ts",
    ]);
  });

  it("a check that names a lint rule the config lacks fails the list", () => {
    expect(unheld(row({ check: "eslint:no-alert" }), tree)).toEqual([
      "web.states.1: the lint has no rule no-alert",
    ]);
  });

  it("a row with no kind fails the list", () => {
    expect(unheld(row({}), tree)).toEqual([
      "web.states.1: has none of check, task, not-this-product, retired",
    ]);
  });

  it("a row with two kinds fails the list", () => {
    expect(
      unheld(row({ check: "here.ts", task: "on the private tracker" }), tree),
    ).toHaveLength(1);
  });

  it("an id listed twice fails the list", () => {
    const twice: Rules = {
      rules: [
        { id: "web.states.1", status: "active", check: "here.ts" },
        { id: "web.states.1", status: "active", check: "here.ts" },
      ],
    };
    expect(unheld(twice, tree)).toEqual(["web.states.1: listed twice"]);
  });

  it("a row that says retired of a live rule fails the list", () => {
    expect(unheld(row({ retired: "nothing owed" }), tree)).toEqual([
      "web.states.1: retired, but its status is active",
    ]);
  });

  it("passes rows the tree holds (the control for the plants above)", () => {
    expect(unheld(row({ check: "here.ts" }), tree)).toEqual([]);
    expect(unheld(row({ check: "eslint:no-console" }), tree)).toEqual([]);
  });
});
