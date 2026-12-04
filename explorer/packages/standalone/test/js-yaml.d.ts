// js-yaml ships no types and the workspace takes no @types for it: the one call
// the boards test makes, which returns what the document holds, unread.
declare module "js-yaml" {
  export function load(text: string): unknown;
}
