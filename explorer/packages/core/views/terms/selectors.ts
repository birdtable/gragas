// The terms view's selectors: every term of the page's rows with its
// literal, its definition and the rules that use it. They read the one parsed
// rows.json and take nothing else (web.structure.5). The join of a term to its
// rules is the one the relations view draws: a rule uses a term when the term's
// slug, as a word, is in the rule's statement or reasoning; the page searches
// nothing beyond the rows. A value the rows do not state is a dash with its
// reason (web.states.5).
import type { RowsDocumentValue } from "../../data/index.ts";
import { dashable, type Dashable } from "../../messages/index.ts";
import { termWords } from "../../selectors/index.ts";

export interface TermRow {
  readonly slug: string;
  readonly literal: Dashable<string>;
  readonly definition: string;
  /** The ids of the rules that use the term, in the rows' order. */
  readonly usedBy: readonly string[];
}

export interface TermsView {
  /** The language the rulebook is written in. */
  readonly language: string;
  readonly rows: readonly TermRow[];
}

/** The ids of the rules that use each term, joined through one map by id. */
function usage(
  document: RowsDocumentValue,
): ReadonlyMap<string, readonly string[]> {
  const prose = new Map<string, string>();
  for (const rule of document.rows["rule-prose"]) {
    prose.set(rule.id, `${rule.statement} ${rule.reasoning}`);
  }
  const out = new Map<string, readonly string[]>();
  for (const term of document.rows.terms) {
    const words = termWords(term.slug);
    const ids: string[] = [];
    for (const [id, text] of prose) {
      if (words.test(text)) ids.push(id);
    }
    out.set(term.slug, ids);
  }
  return out;
}

/** Every term of the rows, with its usage. */
export function termsView(document: RowsDocumentValue): TermsView {
  const used = usage(document);
  return {
    language: document.rows.rulebook[0]?.language ?? "",
    rows: document.rows.terms.map((term): TermRow => ({
      slug: term.slug,
      literal: dashable(
        term.literal === "" ? null : term.literal,
        "absent.none-recorded",
      ),
      definition: term.definition,
      usedBy: used.get(term.slug) ?? [],
    })),
  };
}
