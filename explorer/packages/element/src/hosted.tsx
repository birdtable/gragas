// The one piece the two plugins share, kept in the element so that neither
// plugin holds view logic and no third package exists: the element drawn by
// React at the address a host router holds. A navigation the element asks for
// is cancelled and handed to the router, which writes its own URL and gives the
// element its new address back.
import {
  createElement,
  useCallback,
  useLayoutEffect,
  type ReactElement,
} from "react";
import { define, defaultName } from "./define.ts";
import { navigateEvent } from "./explorer.tsx";

export interface HostedProps {
  /** The rulebook's folder, ending in a slash, or its bundle.json. */
  readonly src: string;
  /** The element's address, read from the host router's URL. */
  readonly location: string;
  /** Called with the address the element moves to; the host routes there. */
  readonly onNavigate: (location: string) => void;
  /** The element's name; define() registers it once. */
  readonly name?: string | undefined;
}

function addressOf(event: Event): string | null {
  if (!(event instanceof CustomEvent)) return null;
  const detail: unknown = event.detail;
  if (typeof detail !== "object" || detail === null) return null;
  const location: unknown = Reflect.get(detail, "location");
  return typeof location === "string" ? location : null;
}

/** The element at the host router's address; its navigations go to the router. */
export function Hosted(props: HostedProps): ReactElement {
  const { src, location, onNavigate, name = defaultName } = props;
  useLayoutEffect(() => {
    define(name);
  }, [name]);
  // A callback ref with a cleanup (React 19): the listener is on the node from
  // the moment it is attached, and moves with it if the router's handler changes.
  const listen = useCallback(
    (element: HTMLElement | null): (() => void) | undefined => {
      if (element === null) return undefined;
      const take = (event: Event): void => {
        const to = addressOf(event);
        if (to === null) return;
        event.preventDefault();
        onNavigate(to);
      };
      element.addEventListener(navigateEvent, take);
      return () => {
        element.removeEventListener(navigateEvent, take);
      };
    },
    [onNavigate],
  );
  return createElement(name, { ref: listen, src, location });
}
