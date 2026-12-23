// The rulebooks view's public entry: the page and the region,
// which the shell's compose.ts is the one file to import.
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
