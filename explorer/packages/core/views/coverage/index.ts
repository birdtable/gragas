// The coverage view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { CoveragePage, coverageSearchSchema } from "./coverage.tsx";

export {
  CoveragePage,
  coverageSearchSchema,
  CoverageRegion,
  type CoverageRegionProps,
} from "./coverage.tsx";
export { coverageView, type CoverageView } from "./model/selectors.ts";
export const coverageManifest = {
  search: coverageSearchSchema,
  Page: CoveragePage,
} as const;
