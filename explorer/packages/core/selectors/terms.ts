// The join of a term to the rules that use it, shared by the terms view and
// the rule view so neither imports the other (arch.ports.8): a rule uses a
// term when the term's slug, as a word, is in the rule's statement or
// reasoning. Pure over the page's rows.
import type { RowsDocumentValue } from "../data/index.ts";

type Rows = RowsDocumentValue["rows"];

/** The pattern that finds a term's slug as a word, a hyphen read as a space too. */
export function termWords(slug: string): RegExp {
  const escaped = slug
    .replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
    .replace(/-/g, "[- ]");
  return new RegExp(`(?<![A-Za-z0-9])${escaped}(?![A-Za-z0-9])`, "i");
}

/**
 * The slugs of the terms a rule's statement or reasoning uses, in the rows'
 * order: the terms view's join read from the rule's side, so the rule view
 * links each one back to its entry in the terms view (gragas#1685, line 1).
 */
export function termsUsedBy(rows: Rows, ruleId: string): readonly string[] {
  const rule = rows["rule-prose"].find((r) => r.id === ruleId);
  if (rule === undefined) return [];
  const prose = `${rule.statement} ${rule.reasoning}`;
  return rows.terms
    .filter((term) => termWords(term.slug).test(prose))
    .map((term) => term.slug);
}
