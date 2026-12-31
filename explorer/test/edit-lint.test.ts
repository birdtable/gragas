// Holds ts.lint-config.4: the edit tier's task lints a file through the warm
// server, with a config that reads no types. Nothing here starts the server.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { ESLint } from "eslint";
import { load } from "js-yaml";
import { describe, expect, it } from "vitest";
import * as z from "zod";

const explorer = fileURLToPath(new URL("../", import.meta.url));

const ConfigSchema = z.object({
  languageOptions: z.object({
    parserOptions: z
      .object({
        project: z.unknown().optional(),
        projectService: z.unknown().optional(),
      })
      .default({}),
  }),
  rules: z.record(z.string(), z.unknown()),
  plugins: z.record(z.string(), z.unknown()),
});
const RuleSchema = z.object({
  meta: z.object({
    docs: z.object({ requiresTypeChecking: z.boolean().optional() }).optional(),
  }),
});
const PluginSchema = z.object({ rules: z.record(z.string(), z.unknown()) });

interface Types {
  /** Whether the parser is told to build a type checker. */
  readonly parsed: boolean;
  /** The rules turned on that need one. */
  readonly rules: readonly string[];
}

async function types(config: string, file: string): Promise<Types> {
  const eslint = new ESLint({ cwd: explorer, overrideConfigFile: config });
  const found = ConfigSchema.parse(await eslint.calculateConfigForFile(file));
  const { project, projectService } = found.languageOptions.parserOptions;
  const needs = (id: string): boolean => {
    const cut = id.lastIndexOf("/");
    const plugin = found.plugins[id.slice(0, cut)];
    if (cut < 0 || plugin === undefined) return false;
    const rule = PluginSchema.parse(plugin).rules[id.slice(cut + 1)];
    return RuleSchema.parse(rule).meta.docs?.requiresTypeChecking === true;
  };
  // a calculated rule is [severity, ...options], 0 for off
  const on = Object.entries(found.rules)
    .filter(([, entry]) => z.array(z.unknown()).parse(entry)[0] !== 0)
    .map(([id]) => id);
  return {
    parsed: Boolean(project) || Boolean(projectService),
    rules: on.filter(needs),
  };
}

const TaskfileSchema = z.object({
  tasks: z.object({
    "explorer-edit-lint": z.object({
      desc: z.string(),
      cmds: z.tuple([z.object({ cmd: z.string() })]),
    }),
  }),
});

describe("edit tier lint", () => {
  const files = [
    "packages/core/data/load.ts",
    "test/edit-lint.test.ts",
    "scripts/notices.ts",
  ];

  it.each(files)("reads no types for %s", async (file) => {
    expect(await types("eslint.edit.config.js", file)).toEqual({
      parsed: false,
      rules: [],
    });
  });

  // both files disable a typed rule, which the edit config turns off
  it("is green on a file that disables a typed rule", async () => {
    const eslint = new ESLint({
      cwd: explorer,
      overrideConfigFile: "eslint.edit.config.js",
    });
    const results = await eslint.lintFiles([
      "packages/standalone/src/routes/index.tsx",
      "packages/standalone/src/routes/rules.$id.tsx",
    ]);
    expect(results).toHaveLength(2);
    expect(results.flatMap((r) => r.messages)).toEqual([]);
  });

  it("would see the types the whole lint reads", async () => {
    const typed = await types("eslint.config.js", "packages/core/data/load.ts");
    expect(typed.parsed).toBe(true);
    expect(typed.rules).toContain("@typescript-eslint/no-floating-promises");
  });

  it("goes through the warm server, which ends by itself", () => {
    const taskfile = TaskfileSchema.parse(
      load(
        readFileSync(new URL("../../Taskfile.yml", import.meta.url), "utf8"),
      ),
    );
    const task = taskfile.tasks["explorer-edit-lint"];
    const [{ cmd }] = task.cmds;
    expect(cmd).toContain(
      "-- node_modules/eslint_d/bin/eslint_d.js --config eslint.edit.config.js ",
    );
    for (const env of [
      "ESLINT_D_MISS=fail",
      "ESLINT_D_IDLE=15",
      "ESLINT_D_PPID=",
      "ESLINT_D_ROOT=",
    ]) {
      expect(cmd.split(" ")).toContain(env);
    }
    expect(task.desc).toContain("does not replace explorer-lint");
  });
});
