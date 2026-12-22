// Written by gragas-generate from the columns of internal/host/assets/queries/page_queries.jsonl and of link.PageWords; edits are lost, so edit the source and run task gen.
import * as z from "zod";

/** The page's rows.json: the version of the program that wrote it, and each page query's rows. */
export const RowsDocument = z.strictObject({
  program: z.string(),
  rows: z.strictObject({
    "rulebook": z.array(
      z.strictObject({
        "language": z.string(),
      }),
    ),
    "rule-prose": z.array(
      z.strictObject({
        "id": z.string(),
        "statement": z.string(),
        "reasoning": z.string(),
      }),
    ),
    "terms": z.array(
      z.strictObject({
        "slug": z.string(),
        "definition": z.string(),
        "literal": z.string(),
      }),
    ),
    "rule-kinds": z.array(
      z.strictObject({
        "id": z.string(),
        "kind": z.string(),
      }),
    ),
    "kinds": z.array(
      z.strictObject({
        "slug": z.string(),
      }),
    ),
    "rules": z.array(
      z.strictObject({
        "id": z.string(),
        "strength": z.string(),
        "status": z.string(),
        "standing": z.enum(["proposed", "enforced", "reviewed", "planned", "advisory", "retired"]),
      }),
    ),
    "parts": z.array(
      z.strictObject({
        "slug": z.string(),
        "name": z.string(),
        "layer": z.string(),
      }),
    ),
    "rule-tools": z.array(
      z.strictObject({
        "id": z.string(),
        "tool": z.string(),
        "rung": z.int(),
        "fix": z.boolean(),
      }),
    ),
    "rule-owners": z.array(
      z.strictObject({
        "id": z.string(),
        "owner": z.string(),
      }),
    ),
    "identity": z.array(
      z.strictObject({
        "name": z.string(),
        "version": z.string(),
        "kind": z.string(),
        "contribution": z.string(),
        "decision_required": z.boolean(),
        "trial_releases": z.int(),
        "review_days": z.int(),
        "licence_rules": z.string(),
        "licence_checker_code": z.string(),
        "licence_presets": z.string(),
      }),
    ),
    "extends": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
      }),
    ),
    "imports": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
        "content_hash": z.string(),
      }),
    ),
    "import-parts": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "part": z.string(),
      }),
    ),
    "marks": z.array(
      z.strictObject({
        "id": z.string(),
        "mark": z.enum(["trial", "blocked", "unproven"]),
      }),
    ),
    "sources": z.array(
      z.strictObject({
        "slug": z.string(),
        "title": z.string(),
      }),
    ),
    "rule-sources": z.array(
      z.strictObject({
        "id": z.string(),
        "source": z.string(),
      }),
    ),
    "rule-parts": z.array(
      z.strictObject({
        "id": z.string(),
        "part": z.string(),
      }),
    ),
    "bindings": z.array(
      z.strictObject({
        "id": z.string(),
        "tool": z.string(),
        "entry": z.string(),
      }),
    ),
    "decisions": z.array(
      z.strictObject({
        "slug": z.string(),
        "title": z.string(),
      }),
    ),
    "decision-cites": z.array(
      z.strictObject({
        "id": z.string(),
        "kind": z.string(),
        "ref": z.string(),
      }),
    ),
  }),
});

export type RowsDocumentValue = z.output<typeof RowsDocument>;
