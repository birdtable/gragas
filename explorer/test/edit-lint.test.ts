// Holds ts.lint-config.4: the edit tier's task lints a file through the warm
// server, with a config that reads no types. Nothing here starts the server.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { ESLint } from "eslint";
import { load } from "js-yaml";
import { describe, expect, it } from "vitest";
import * as z from "zod";
import { types } from "./lint-types.ts";

const explorer = fileURLToPath(new URL("../", import.meta.url));

// one linter for the whole file (ts.cycle.7)
const eslint = new ESLint({
  cwd: explorer,
  overrideConfigFile: "eslint.edit.config.js",
});

const TaskfileSchema = z.object({
  tasks: z.object({
    "explorer-edit-lint": z.object({
      desc: z.string(),
      cmds: z.tuple([
        z.object({ cmd: z.string() }),
        z.object({ cmd: z.string() }),
      ]),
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
    expect(await types(eslint, file)).toEqual({
      parsed: false,
      rules: [],
    });
  });

  // both files disable a typed rule, which the edit config turns off
  it("is green on a file that disables a typed rule", async () => {
    const results = await eslint.lintFiles([
      "packages/standalone/src/routes/index.tsx",
      "packages/standalone/src/routes/rules.$id.tsx",
    ]);
    expect(results).toHaveLength(2);
    expect(results.flatMap((r) => r.messages)).toEqual([]);
  });

  it("goes through the warm server, which ends by itself", () => {
    const taskfile = TaskfileSchema.parse(
      load(
        readFileSync(new URL("../../Taskfile.yml", import.meta.url), "utf8"),
      ),
    );
    const task = taskfile.tasks["explorer-edit-lint"];
    // the first command refuses a FILE that reads as an option
    // (internal/edit_lint_night_test.go)
    const [, { cmd }] = task.cmds;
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
