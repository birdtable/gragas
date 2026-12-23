// The element's address: the same hash-route form the standalone explorer
// writes (`/rules?part=lang%2Ftypescript`, `/rules/<id>`), read and written by
// pure functions, so a host router can carry it in its own URL. Nothing here
// touches the document or the host's URL; the element hands a new address to
// its host by an event, and the host decides where it lives.
import {
  destinationPath,
  parseDestination,
  searchPairs,
  searchText,
} from "@gragas/core";
import { views } from "./compose.ts";
import { isViewId, type ViewId } from "./view-ids.ts";

type Query = Readonly<Record<string, unknown>>;

/** A view the address names, with its parameters and its raw search. */
export interface Place {
  readonly view: ViewId;
  /** The address without its search: the path a new search is written to. */
  readonly path: string;
  readonly params: Readonly<Record<string, string>>;
  readonly query: Query;
}

/** Why an address or an attribute names no view the element draws. */
export type Refusal =
  | { readonly kind: "here" }
  | { readonly kind: "unknown"; readonly view: string }
  | { readonly kind: "needs-rule"; readonly view: "rule" | "relations" };

export type Resolved =
  | { readonly ok: true; readonly place: Place }
  | { readonly ok: false; readonly refusal: Refusal };

/** The attributes that preset a view's filters. */
export interface Presets {
  readonly part?: string | undefined;
  readonly kind?: string | undefined;
  readonly rule?: string | undefined;
  readonly standing?: string | undefined;
}

// A search value is JSON where it reads as JSON, else the text itself: the
// router's own form, so an address written by either side reads the same.
function readValue(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
}

function writeValue(value: unknown): string {
  if (typeof value !== "string") return JSON.stringify(value);
  return readValue(value) === value ? value : JSON.stringify(value);
}

/** An address from a path and a search; an undefined value is left out. */
export function formatLocation(path: string, query: Query): string {
  const text = searchText(
    Object.entries(query).flatMap(([key, value]): [string, string][] =>
      value === undefined ? [] : [[key, writeValue(value)]],
    ),
  );
  return text === "" ? path : `${path}?${text}`;
}

/** The search of an address as its pairs, in order. */
function pairsOf(location: string): [string, string][] {
  const mark = location.indexOf("?");
  return searchPairs(mark < 0 ? "" : location.slice(mark + 1));
}

/** The view's own keys of a place's search, the host's left out. */
export function ownQuery(place: Place): Query {
  return Object.fromEntries(
    Object.entries(place.query).filter(([key]) => views[place.view].owns(key)),
  );
}

/**
 * The address of a new search at the same view: the host's own keys stay as
 * the address it came from had them.
 */
export function searchedAddress(
  from: string,
  place: Place,
  next: Query,
): string {
  const own = formatLocation(place.path, next);
  const host = searchText(
    pairsOf(from).filter(([key]) => !views[place.view].owns(key)),
  );
  if (host === "") return own;
  return `${own}${own.includes("?") ? "&" : "?"}${host}`;
}

const refused = (refusal: Refusal): Resolved => ({ ok: false, refusal });

/** The view an address names, or why it names none. */
export function parseLocation(location: string): Resolved {
  const mark = location.indexOf("?");
  const path = mark < 0 ? location : location.slice(0, mark);
  // Built from the pairs, never by assignment, so a key such as __proto__ is
  // a key and not the object's prototype.
  const query: Query = Object.fromEntries(
    pairsOf(location).map(([key, value]): [string, unknown] => [
      key,
      readValue(value),
    ]),
  );
  const place = (view: ViewId, params = {}): Resolved => ({
    ok: true,
    place: { view, path, params, query },
  });
  const destination = parseDestination(path);
  if (destination?.route === "rule")
    return place("rule", { id: destination.id });
  if (destination?.route === "relations") {
    return place("relations", { kind: destination.kind, id: destination.id });
  }
  const head = path.split("/")[1] ?? "";
  if (head === "") return place("rules");
  if (head === "here") return refused({ kind: "here" });
  if (path.split("/").length === 2 && isViewId(head) && head !== "rule") {
    return head === "relations"
      ? refused({ kind: "needs-rule", view: "relations" })
      : place(head);
  }
  return refused({ kind: "unknown", view: head });
}

/**
 * The address a host's attributes name when it sets no location: the view
 * (the rules view when none), with each preset the view's own schema takes.
 * A preset the view has no filter for is left out, never an error.
 */
export function presetLocation(
  view: string | undefined,
  presets: Presets,
): Resolved {
  const name = view ?? "rules";
  if (name === "here") return refused({ kind: "here" });
  if (!isViewId(name)) return refused({ kind: "unknown", view: name });
  if (name === "rule" || name === "relations") {
    const id = presets.rule;
    if (id === undefined || id === "")
      return refused({ kind: "needs-rule", view: name });
    return parseLocation(
      destinationPath(
        name === "rule"
          ? { route: "rule", id }
          : { route: "relations", kind: "rule", id },
      ),
    );
  }
  const query: Record<string, string> = {};
  for (const key of ["part", "kind", "standing"] as const) {
    const value = presets[key];
    if (value !== undefined && views[name].accepts(key, value))
      query[key] = value;
  }
  return parseLocation(formatLocation(`/${name}`, query));
}
