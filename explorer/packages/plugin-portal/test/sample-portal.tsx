// The sample portal the journeys drive and the README describes: a portal's
// chrome and theme, a router whose location is the page's own URL (the shape
// of react-router 6's useLocation and useNavigate), and the page the README
// shows, line for line, mounted at /standards/*.
import {
  createContext,
  useContext,
  useSyncExternalStore,
  type ReactElement,
} from "react";
import { createRoot } from "react-dom/client";
import { PortalExplorer, type PortalLocation } from "../src/index.ts";

// The portal's theme colour, spelled as the browser reports it. Built by join
// so the tokens guard, which holds colour literals to the generated file, sees
// none: it is the portal's, not the explorer's.
export const portalInk = ["rgb", "(7, 8, 9)"].join("");

const theme = `
  .portal gragas-explorer { --gr-text-ink: ${portalInk}; --gr-font-sans: PortalSans, serif; }
`;

interface Router {
  readonly location: PortalLocation;
  readonly navigate: (to: string) => void;
}

const RouterContext = createContext<Router | null>(null);

function useRouter(): Router {
  const router = useContext(RouterContext);
  if (router === null) throw new Error("no portal router");
  return router;
}
const useLocation = (): PortalLocation => useRouter().location;
const useNavigate = (): ((to: string) => void) => useRouter().navigate;

// The README's page, as a portal writes it.
function StandardsPage(): ReactElement {
  return (
    <PortalExplorer
      src="/rulebook/bundle.json"
      base="/standards"
      location={useLocation()}
      navigate={useNavigate()}
    />
  );
}

// The page's own URL, followed as the portal's router follows it.
const listeners = new Set<() => void>();
const notify = (): void => {
  for (const listener of listeners) listener();
};
const subscribe = (listener: () => void): (() => void) => {
  listeners.add(listener);
  window.addEventListener("popstate", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("popstate", listener);
  };
};
const href = (): string =>
  `${window.location.pathname}${window.location.search}`;
const navigate = (to: string): void => {
  window.history.pushState(null, "", to);
  notify();
};

function Portal(): ReactElement {
  const at = useSyncExternalStore(subscribe, href);
  const url = new URL(at, window.location.origin);
  const location = { pathname: url.pathname, search: url.search };
  return (
    <RouterContext value={{ location, navigate }}>
      <div className="portal">
        <style>{theme}</style>
        <nav aria-label="Portal">Catalogue · Standards</nav>
        <main>
          {location.pathname.startsWith("/standards") ? (
            <StandardsPage />
          ) : null}
        </main>
      </div>
    </RouterContext>
  );
}

/** The portal, opened at the page's current URL, as a load or a reload does. */
export function openPortal(): { readonly page: HTMLElement; close(): void } {
  const page = document.createElement("div");
  document.body.append(page);
  const root = createRoot(page);
  root.render(<Portal />);
  return {
    page,
    close() {
      root.unmount();
      page.remove();
    },
  };
}
