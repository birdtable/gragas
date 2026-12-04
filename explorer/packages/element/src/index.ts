// The element's public entry: importing it reads nothing and starts nothing
// (ts.modules.4). A host calls `define()` to register `<gragas-explorer>`.
export { define, defaultName } from "./define.ts";
export { Hosted, type HostedProps } from "./hosted.tsx";
export {
  navigateEvent,
  type ExplorerProps,
  type NavigateDetail,
} from "./explorer.tsx";
export {
  formatLocation,
  parseLocation,
  presetLocation,
  type Place,
  type Presets,
  type Refusal,
  type Resolved,
} from "./location.ts";
export { viewIds, wideViews, type ViewId } from "./view-ids.ts";
