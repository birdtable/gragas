// The attention view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import { AttentionPage, attentionSearchSchema } from "./attention.tsx";

export {
  AttentionPage,
  attentionSearchSchema,
  AttentionRegion,
  type AttentionRegionProps,
} from "./attention.tsx";
export { attentionView, type AttentionView } from "./model/selectors.ts";
export const attentionManifest = {
  search: attentionSearchSchema,
  Page: AttentionPage,
} as const;
