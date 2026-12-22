// The docs platform's route: the element at the address the page's hash holds.
// A docs site's router (react-router 5's history, which a Docusaurus-style
// site hands each route component) is the one source of the address: the
// element's moves are pushed onto it, so reload and Back behave as in any page
// of the site. The plugin holds no view logic and fetches nothing itself.
import { Hosted } from "@gragas/element";
import { useCallback, useSyncExternalStore, type ReactElement } from "react";

/** The part of the site's URL the router reads. */
export interface DocsLocation {
  readonly pathname: string;
  readonly search: string;
  readonly hash: string;
}

/** The site router's history: what the route reads, follows and writes. */
export interface DocsHistory {
  readonly location: DocsLocation;
  push(path: string): void;
  replace(path: string): void;
  listen(listener: () => void): () => void;
}

export interface DocsExplorerProps {
  /** The rulebook's folder, ending in a slash, or its bundle.json. */
  readonly src: string;
  readonly history: DocsHistory;
}

/** The element's address in a hash: `#/rules?part=go` is `/rules?part=go`. */
export function hashAddress(hash: string): string {
  const address = hash.startsWith("#") ? hash.slice(1) : hash;
  return address === "" ? "/" : address;
}

/** The explorer on the route, its address in the hash. */
export function DocsExplorer(props: DocsExplorerProps): ReactElement {
  const { src, history } = props;
  const subscribe = useCallback(
    (changed: () => void): (() => void) => history.listen(changed),
    [history],
  );
  const hash = useSyncExternalStore(subscribe, () => history.location.hash);
  const onNavigate = useCallback(
    (to: string): void => {
      const { pathname, search } = history.location;
      history.push(`${pathname}${search}#${to}`);
    },
    [history],
  );
  return (
    <Hosted src={src} location={hashAddress(hash)} onNavigate={onNavigate} />
  );
}

export interface DocsRouteOptions {
  /** The rulebook's folder, ending in a slash, or its bundle.json. */
  readonly src: string;
  /** The route's path in the site; `/standards/explorer` when not given. */
  readonly path?: string | undefined;
}

/** A route of the site's route table, as react-router-config reads one. */
export interface DocsRoute {
  readonly path: string;
  readonly exact: true;
  readonly component: (props: {
    readonly history: DocsHistory;
  }) => ReactElement;
}

export const defaultPath = "/standards/explorer";

/** The one route the plugin adds: the explorer at `path`. */
export function docsRoute(options: DocsRouteOptions): DocsRoute {
  const { src, path = defaultPath } = options;
  function ExplorerRoute(props: {
    readonly history: DocsHistory;
  }): ReactElement {
    return <DocsExplorer src={src} history={props.history} />;
  }
  return { path, exact: true, component: ExplorerRoute };
}
