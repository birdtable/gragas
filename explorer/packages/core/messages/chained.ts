// A line of any number of parts, joined two at a time by the one message that
// names the punctuation (web.content.9).
import type { Say } from "./say.ts";

export function chained(
  say: Say,
  key: "part.clauses" | "part.items",
  parts: readonly string[],
): string {
  return parts.length === 0
    ? ""
    : parts.reduce((first, next) => say(key, { first, next }));
}
