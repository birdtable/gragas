// The rule view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { RulePage, ruleSearchSchema } from "./rule.tsx";

export {
  RulePage,
  RuleRegion,
  ruleSearchSchema,
  termHref,
  type RuleRegionProps,
} from "./rule.tsx";
export { ruleHistory, ruleView, type RuleView } from "./model/selectors.ts";
export const ruleManifest = {
  search: ruleSearchSchema,
  Page: RulePage,
} as const;
