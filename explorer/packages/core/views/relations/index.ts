// The relations view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { RelationsPage, relationsSearchSchema } from "./relations.tsx";

export {
  RelationsPage,
  relationsSearchSchema,
  RelationsRegion,
  type RelationsRegionProps,
} from "./relations.tsx";
export { releaseTools, relationsView } from "./model/selectors.ts";
export const relationsManifest = {
  search: relationsSearchSchema,
  Page: RelationsPage,
} as const;
