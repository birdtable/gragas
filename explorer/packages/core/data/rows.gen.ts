// Written by gragas-generate from the columns of internal/host/assets/queries/page_queries.jsonl and of link.PageSets; edits are lost, so edit the source and run task gen.
import * as z from "zod";

/** The page's rows.json: the version of the program that wrote it, and each set of rows: a page query's, or one the engine computes. */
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
      }),
    ),
    "parts": z.array(
      z.strictObject({
        "slug": z.string(),
        "name": z.string(),
        "layer": z.string(),
        "place": z.int(),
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
    "standing": z.array(
      z.strictObject({
        "id": z.string(),
        "standing": z.enum(["proposed", "enforced", "reviewed", "planned", "advisory", "retired"]),
      }),
    ),
    "marks": z.array(
      z.strictObject({
        "id": z.string(),
        "mark": z.enum(["trial", "blocked", "unproven"]),
      }),
    ),
  }),
});

export type RowsDocumentValue = z.output<typeof RowsDocument>;
