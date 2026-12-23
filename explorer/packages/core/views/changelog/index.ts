// The changelog view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { ChangelogPage, changelogSearchSchema } from "./changelog.tsx";

export {
  ChangelogPage,
  changelogSearchSchema,
  ChangelogRegion,
  type ChangelogRegionProps,
} from "./changelog.tsx";
export { changelogView, type ChangelogView } from "./model/selectors.ts";
export const changelogManifest = {
  search: changelogSearchSchema,
  Page: ChangelogPage,
} as const;
