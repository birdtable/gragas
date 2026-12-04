// The names of the eleven rulebook views a host may give the element's view
// attribute (spec S38), apart from the views themselves, so the element's
// public types name no part of core.
export const viewIds = [
  "rules",
  "rule",
  "relations",
  "rulebooks",
  "tools",
  "coverage",
  "standing",
  "health",
  "changelog",
  "terms",
  "attention",
] as const;

export type ViewId = (typeof viewIds)[number];

/** The views too wide for a part page's slot: they link to the full explorer. */
export const wideViews: readonly ViewId[] = [
  "relations",
  "rulebooks",
  "coverage",
  "changelog",
];

export function isViewId(name: string): name is ViewId {
  return viewIds.some((id) => id === name);
}
