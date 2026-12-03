// The service-portal plugin's public entry: importing it reads nothing and
// starts nothing (ts.modules.4). The page defines the element when it mounts.
export {
  PortalExplorer,
  portalAddress,
  portalPath,
  type PortalExplorerProps,
  type PortalLocation,
} from "./portal-explorer.tsx";
