// The service portal's page: the element at the address the portal's own URL
// holds below the page's base. A portal's router (react-router 6's location and
// navigate, which a Backstage-style app hands every page) is the one source of
// the address, so `/standards/rules?part=go` is the rules list filtered to go,
// and a reload or a shared link opens the same view. The plugin holds no view
// logic and fetches nothing itself.
import { Hosted } from "@gragas/element";
import { useCallback, type ReactElement } from "react";

/** The part of the portal's URL the page reads: react-router's location. */
export interface PortalLocation {
  readonly pathname: string;
  readonly search: string;
}

export interface PortalExplorerProps {
  /** The bundle's URL (bundle.json), or the folder that holds it. */
  readonly src: string;
  /** Where the page is mounted in the portal, such as `/standards`. */
  readonly base: string;
  /** The portal router's location: `useLocation()`. */
  readonly location: PortalLocation;
  /** The portal router's move: `useNavigate()`. */
  readonly navigate: (to: string) => void;
}

const trimmed = (base: string): string => base.replace(/\/+$/, "");

/**
 * The element's address in the portal's URL: the path below `base`, with the
 * query. `/standards/rules?part=go` under `/standards` is `/rules?part=go`.
 */
export function portalAddress(location: PortalLocation, base: string): string {
  const root = trimmed(base);
  const { pathname, search } = location;
  const below =
    pathname === root || pathname === `${root}/`
      ? "/"
      : pathname.startsWith(`${root}/`)
        ? pathname.slice(root.length)
        : "/";
  return `${below}${search}`;
}

/** The portal's URL for an element address: `/rules` under `/standards`. */
export function portalPath(address: string, base: string): string {
  return `${trimmed(base)}${address}`;
}

/** The explorer as a portal page, its address in the portal's URL. */
export function PortalExplorer(props: PortalExplorerProps): ReactElement {
  const { src, base, location, navigate } = props;
  const onNavigate = useCallback(
    (to: string): void => {
      navigate(portalPath(to, base));
    },
    [navigate, base],
  );
  return (
    <Hosted
      src={src}
      location={portalAddress(location, base)}
      onNavigate={onNavigate}
    />
  );
}
