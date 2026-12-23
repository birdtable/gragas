// The terms view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { TermsPage, termsSearchSchema } from "./terms.tsx";

export {
  TermsPage,
  termsSearchSchema,
  TermsRegion,
  type TermsRegionProps,
} from "./terms.tsx";
export { termsView, type TermsView } from "./model/selectors.ts";
export const termsManifest = {
  search: termsSearchSchema,
  Page: TermsPage,
} as const;
