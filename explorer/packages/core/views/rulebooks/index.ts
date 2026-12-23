// The rulebooks view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { RulebooksPage, rulebooksSearchSchema } from "./rulebooks.tsx";

export {
  RulebooksPage,
  rulebooksSearchSchema,
  RulebooksRegion,
  type RulebooksRegionProps,
} from "./rulebooks.tsx";
export {
  ruleMapRows,
  rulebooksView,
  type RulebooksView,
} from "./model/selectors.ts";
export const rulebooksManifest = {
  search: rulebooksSearchSchema,
  Page: RulebooksPage,
} as const;
