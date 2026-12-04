// The join of a term to the rules that use it, shared by the terms view and
// the rule view so neither imports the other (arch.ports.8): a rule uses a
// term when the term's slug, as a word, is in the rule's statement or
// reasoning. Pure over the parsed bundle.
import type { BundleDocument } from "@gragas/contract";
import type * as z from "zod";

type Bundle = z.output<typeof BundleDocument>;

/** The pattern that finds a term's slug as a word, a hyphen read as a space too. */
export function termWords(slug: string): RegExp {
  const escaped = slug
    .replace(/[.*+?^${}()|[\]\\]/g, "\\$&")
    .replace(/-/g, "[- ]");
  return new RegExp(`(?<![A-Za-z0-9])${escaped}(?![A-Za-z0-9])`, "i");
}

/**
 * The slugs of the terms a rule's statement or reasoning uses, in the bundle's
 * order: the terms view's join read from the rule's side, so the rule view
 * links each one back to its entry in the terms view (gragas#1685, line 1).
 */
export function termsUsedBy(bundle: Bundle, ruleId: string): readonly string[] {
  const rule = bundle.rules.find((r) => r.id === ruleId);
  if (rule === undefined) return [];
  const prose = `${rule.statement} ${rule.reasoning}`;
  return bundle.terms
    .filter((term) => termWords(term.slug).test(prose))
    .map((term) => term.slug);
}
