// The element's React root: one view of the rulebook, chosen by
// the host's attributes or by its location, inside the element's shadow root.
// It owns no URL. A link inside the element, or a page's new search, becomes a
// `gragas-navigate` event on the element; a host router that cancels it sets
// `location` itself, and a host that does not leaves the element to move on
// its own. The bundle is read from `src` only once the element is on a page.
import { CONTRACT_VERSION, CURRENT_MAJOR } from "@gragas/contract";
import {
  bundleQuery,
  createExplorerClient,
  createMessages,
  documentBase,
  missingFrame,
  previousMajor,
  viewMarks,
  type DataSource,
} from "@gragas/core";
import { QueryClientProvider, useQuery } from "@tanstack/react-query";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactElement,
  type ReactNode,
} from "react";
import {
  formatLocation,
  parseLocation,
  presetLocation,
  type Place,
  type Refusal,
  type Resolved,
} from "./location.ts";
import { views, viewStyles, wideViews } from "./compose.ts";

const say = createMessages("en");

/** The event a host router listens for; its detail is the new location. */
export const navigateEvent = "gragas-navigate";

export interface NavigateDetail {
  readonly location: string;
}

export interface ExplorerProps {
  /** The bundle's URL (bundle.json), or the folder that holds it. */
  readonly src?: string | undefined;
  readonly view?: string | undefined;
  readonly part?: string | undefined;
  readonly kind?: string | undefined;
  readonly rule?: string | undefined;
  readonly standing?: string | undefined;
  /** The address the host's router holds; it wins over view and presets. */
  readonly location?: string | undefined;
  /** The full explorer (the docs plugin's route or the iframe page). */
  readonly full?: string | undefined;
  /** The shadow root r2wc draws into (an element, when a test mounts it). */
  readonly container?: HTMLElement | ShadowRoot | undefined;
  /** The contract this reader reads; no attribute sets it (tests do). */
  readonly reader?: Reader | undefined;
}

/** A reader's contract: its major, and the version it names in the notice. */
export interface Reader {
  readonly major: number;
  readonly version: string;
}

const thisReader: Reader = { major: CURRENT_MAJOR, version: CONTRACT_VERSION };

let sheet: CSSStyleSheet | undefined;

/** The views' stylesheet, built once, when the first element mounts. */
function shared(): CSSStyleSheet {
  if (sheet === undefined) {
    sheet = new CSSStyleSheet();
    sheet.replaceSync(viewStyles);
  }
  return sheet;
}

/** Gives a shadow root the element's one shared stylesheet. */
function adopt(root: ShadowRoot): void {
  root.adoptedStyleSheets = [shared()];
}

function refusalText(refusal: Refusal): string {
  if (refusal.kind === "here") return say("element.view.here");
  if (refusal.kind === "unknown")
    return say("element.view.unknown", { view: refusal.view });
  return say("element.view.needs-rule", { view: refusal.view });
}

function Notices({
  source,
  reader,
}: Readonly<{ source: DataSource; reader: Reader }>): ReactElement | null {
  const bundle = useQuery(bundleQuery(source));
  const value = bundle.data?.value ?? null;
  if (value === null) return null;
  const older = previousMajor(value, reader.major, reader.version);
  return (
    <>
      {viewMarks(value).unreleased ? (
        <p role="note">{say("shell.unreleased")}</p>
      ) : null}
      {older === null ? null : (
        <p role="note" data-notice="previous-major">
          {say("shell.previous-major", {
            contract: older.contract,
            reader: older.reader,
          })}
        </p>
      )}
    </>
  );
}

function View({
  place,
  full,
  navigate,
}: Readonly<{
  place: Place;
  full: string | undefined;
  navigate: (to: string) => void;
}>): ReactElement {
  return (
    <>
      {views[place.view].draw(place.query, place.params, (next) => {
        navigate(formatLocation(place.path, next));
      })}
      {full !== undefined && wideViews.includes(place.view) ? (
        <p>
          <a href={`${full}#${formatLocation(place.path, place.query)}`}>
            {say("element.open-full")}
          </a>
        </p>
      ) : null}
    </>
  );
}

export function Explorer(props: ExplorerProps): ReactElement {
  const { src, view, location, full, container, reader = thisReader } = props;
  const { part, kind, rule, standing } = props;
  const root = useRef<HTMLDivElement>(null);
  const [client] = useState(createExplorerClient);
  // The address the element moved to by itself, kept while every input it was
  // drawn from (the view, the presets and the host's location) is unchanged: a
  // change to any of them is the host's, and wins.
  const [own, setOwn] = useState<{ from: string; to: string } | null>(null);
  const inputs = JSON.stringify([view, part, kind, rule, standing, location]);
  // The inputs as last committed, for a move: a click can reach the listener
  // before the passive effect that would hand it a fresh `navigate` has run
  // (WebKit runs a task between the two), and a move keyed to the inputs
  // before would be dropped at once. A layout effect runs in the commit.
  const committed = useRef(inputs);
  useLayoutEffect(() => {
    committed.current = inputs;
  }, [inputs]);
  const source = useMemo<DataSource | null>(
    () =>
      src === undefined || src === ""
        ? null
        : {
            base: documentBase(src, document.baseURI),
            inline: { read: () => undefined },
          },
    [src],
  );

  useLayoutEffect(() => {
    if (container instanceof ShadowRoot) adopt(container);
  }, [container]);

  const current = own !== null && own.from === inputs ? own.to : location;
  const resolved: Resolved =
    current === undefined
      ? presetLocation(view, { part, kind, rule, standing })
      : parseLocation(current);

  const navigate = useCallback(
    (to: string): void => {
      const host = container instanceof ShadowRoot ? container.host : container;
      const event = new CustomEvent<NavigateDetail>(navigateEvent, {
        detail: { location: to },
        bubbles: true,
        composed: true,
        cancelable: true,
      });
      const moved = host?.dispatchEvent(event) ?? true;
      if (moved) setOwn({ from: committed.current, to });
    },
    [container],
  );

  // A link a view draws is a hash route (`#/rules/<id>`): followed inside the
  // element, it would write the host's URL, so it becomes a navigation.
  useEffect(() => {
    const node = root.current;
    if (node === null) return undefined;
    const follow = (event: MouseEvent): void => {
      if (
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link =
        event.target instanceof Element ? event.target.closest("a") : null;
      const href = link?.getAttribute("href") ?? "";
      if (!href.startsWith("#/")) return;
      event.preventDefault();
      navigate(href.slice(1));
    };
    node.addEventListener("click", follow);
    return () => {
      node.removeEventListener("click", follow);
    };
  }, [navigate]);

  // One frame of three, chosen before the markup: a ternary's condition between
  // two tags reads as JSX text to the sentence-literal guard.
  let body: ReactNode;
  if (source === null)
    body = (
      <section data-view="data" data-state="missing">
        <p role="alert">{missingFrame("bundle.json")}</p>
      </section>
    );
  else if (!resolved.ok)
    body = (
      <section data-view="error" data-state="refused">
        <p role="alert">{refusalText(resolved.refusal)}</p>
      </section>
    );
  else
    body = (
      <>
        <Notices source={source} reader={reader} />
        <View place={resolved.place} full={full} navigate={navigate} />
      </>
    );

  return (
    <QueryClientProvider client={client}>
      <div ref={root} data-explorer="" data-part="">
        {body}
      </div>
    </QueryClientProvider>
  );
}
