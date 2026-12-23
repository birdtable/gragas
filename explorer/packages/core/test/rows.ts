// The page's rows of the fixture release, and the documents a test host serves
// beside its report; no hand-written document. The rows are written once, from
// the fixture release; the schema is made from the page queries' columns and
// refuses a column that is missing or unknown.
import rowsText from "./fixtures/rows.json?raw";
import { RowsDocument, type RowsDocumentValue } from "../data/index.ts";

export function rowsOf(): RowsDocumentValue {
  return RowsDocument.parse(JSON.parse(rowsText));
}

export function fixtureDocuments(
  rows: RowsDocumentValue = rowsOf(),
): readonly Readonly<{ file: string; text: string }>[] {
  return [{ file: "rows.json", text: JSON.stringify(rows) }];
}

/** The tables that hold what a rule itself says, each row under the rule's id. */
const ofRules = [
  "rule-prose",
  "marks",
  "rule-kinds",
  "rules",
  "rule-tools",
  "rule-owners",
  "rule-pairs",
  "rule-bindings",
  "rule-decisions",
  "rule-sources",
  "rule-relations",
  "rule-replacements",
  "rule-reviews",
  "rule-zero-by",
  "rule-settled",
  "rule-trials",
  "rule-parts",
  "rules-imported",
] as const;

/** The page without the rules `keep` refuses; what is bound to them stays. */
export function keepRules(
  page: RowsDocumentValue,
  keep: (id: string) => boolean,
): RowsDocumentValue {
  const kept = ofRules.map((name) => [
    name,
    page.rows[name].filter((row) => keep(row.id)),
  ]);
  return {
    ...page,
    rows: { ...page.rows, ...Object.fromEntries(kept) },
  };
}
