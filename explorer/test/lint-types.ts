// What a linter's calculated config reads of types for one file. The caller
// hands in the linter, so each test file builds its own only once.
import type { ESLint } from "eslint";
import * as z from "zod";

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

export async function types(eslint: ESLint, file: string): Promise<Types> {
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
