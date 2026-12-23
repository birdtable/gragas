// The health view's public entry: the page, the manifest its route hands
// the shell (arch.ports.13), and what an embed mounts.
import * as z from "zod";
import { HealthPage } from "./health.tsx";

export { HealthPage, HealthRegion, type HealthRegionProps } from "./health.tsx";
export { healthView, type HealthView } from "./model/selectors.ts";
// The view takes no search.
export const healthManifest = {
  search: z.strictObject({}),
  Page: HealthPage,
} as const;
