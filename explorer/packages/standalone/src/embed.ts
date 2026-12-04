// Embed mode's two pure reads of an address (S38). The mode is the route's
// `embed=1`, read once when the iframe entry starts. The key is the entry's
// own, so it is taken out of the route before a view's strict search schema
// reads it.

/** The query parts of a route (`/rules?a=1&b=2`), as written. */
function parts(route: string): readonly string[] {
  const at = route.indexOf("?");
  if (at < 0) return [];
  return route
    .slice(at + 1)
    .split("&")
    .filter((p) => p !== "");
}

/** True when the hash's route asks for embed mode (`#/rules?embed=1`). */
export function embedRequested(hash: string): boolean {
  const route = hash.startsWith("#") ? hash.slice(1) : hash;
  return parts(route).includes("embed=1");
}

/**
 * The route without the named keys. The other parts are kept as written,
 * never decoded and encoded again, so the router reads them as it would have.
 */
export function withoutKeys(route: string, keys: readonly string[]): string {
  const at = route.indexOf("?");
  if (at < 0 || keys.length === 0) return route;
  const kept = parts(route).filter(
    (p) => !keys.includes(p.split("=")[0] ?? ""),
  );
  const path = route.slice(0, at);
  return kept.length === 0 ? path : `${path}?${kept.join("&")}`;
}

export function postAside(): void {
  window.parent.postMessage("aside", "*");
}
