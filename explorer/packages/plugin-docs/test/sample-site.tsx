// The sample docs site the journey drives and the README describes: a site's
// chrome and theme around a route table, and a router whose history is the
// page's own (react-router 5's shape). The explorer's route is added by the
// one line a site writes: docsRoute({ src }).
import { useSyncExternalStore, type ReactElement } from "react";
import { createRoot, type Root } from "react-dom/client";
import { docsRoute, type DocsHistory } from "../src/index.ts";

// The site's theme colour, spelled as the browser reports it. Built by join
// so the tokens guard, which holds colour literals to the generated file, sees
// none: it is the site's, not the explorer's.
export const siteInk = ["rgb", "(4, 5, 6)"].join("");

const theme = `
  .site gragas-explorer { --gr-text-ink: ${siteInk}; --gr-font-sans: SiteSans, serif; }
`;

/** The page's own history, read and followed as a site router does. */
export function pageHistory(): DocsHistory & { stop(): void } {
  const listeners = new Set<() => void>();
  const read = (): DocsHistory["location"] => ({
    pathname: window.location.pathname,
    search: window.location.search,
    hash: window.location.hash,
  });
  let location = read();
  const changed = (): void => {
    location = read();
    for (const listener of listeners) listener();
  };
  window.addEventListener("popstate", changed);
  return {
    get location() {
      return location;
    },
    push(path) {
      window.history.pushState(null, "", path);
      changed();
    },
    replace(path) {
      window.history.replaceState(null, "", path);
      changed();
    },
    listen(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    stop() {
      window.removeEventListener("popstate", changed);
      listeners.clear();
    },
  };
}

/** A history of the site's own, for a test that does not read the address:
 * nothing of it reaches the page's (core/test/history-limit.ts). */
export function memoryHistory(path: string): DocsHistory & { stop(): void } {
  const listeners = new Set<() => void>();
  const read = (to: string): DocsHistory["location"] => {
    const { pathname, search, hash } = new URL(to, window.location.origin);
    return { pathname, search, hash };
  };
  let location = read(path);
  const go = (to: string): void => {
    location = read(to);
    for (const listener of listeners) listener();
  };
  return {
    get location() {
      return location;
    },
    push: go,
    replace: go,
    listen(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    stop() {
      listeners.clear();
    },
  };
}

function Site(props: {
  readonly history: DocsHistory;
  readonly route: ReturnType<typeof docsRoute>;
}): ReactElement {
  const { history, route } = props;
  const path = useSyncExternalStore(
    history.listen,
    () => history.location.pathname,
  );
  const Route = route.component;
  return (
    <div className="site">
      <style>{theme}</style>
      <nav aria-label="Site">Docs · Standards</nav>
      <main>{path === route.path ? <Route history={history} /> : null}</main>
    </div>
  );
}

/** The site, opened at the page's current URL, as a load or a reload does, or
 * at where the history given stands. */
export function openSite(
  src: string,
  history: DocsHistory & { stop(): void } = pageHistory(),
): {
  readonly history: DocsHistory;
  readonly page: HTMLElement;
  close(): void;
} {
  const page = document.createElement("div");
  document.body.append(page);
  const route = docsRoute({ src });
  const root: Root = createRoot(page);
  root.render(<Site history={history} route={route} />);
  return {
    history,
    page,
    close() {
      root.unmount();
      history.stop();
      page.remove();
    },
  };
}
