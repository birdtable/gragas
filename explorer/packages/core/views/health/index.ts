// The health view's public entry: the page and the manifest's
// pieces, which the shell's compose.ts is the one file to import.
export { HealthPage, HealthRegion, type HealthRegionProps } from "./health.tsx";
export { healthView, type HealthView } from "./model/selectors.ts";
