// ts.lint-config.4: the config of the edit tier's lint, one changed file through
// a warm server (`task explorer-edit-lint`). It is eslint.config.js with no type
// information, so it misses every rule that needs types: `task explorer-lint`
// stays typed and whole, and nothing this config passes is proved by it.
import tseslint from "typescript-eslint";
import typed from "./eslint.config.js";

export default [
  ...typed,
  tseslint.configs.disableTypeChecked,
  // A disable of a typed rule reads as unused with the rule off; explorer-lint
  // still refuses an unused one.
  { linterOptions: { reportUnusedDisableDirectives: "off" } },
];
