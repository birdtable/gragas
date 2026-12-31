// Written by gragas-generate from the columns of internal/host/assets/queries/page_queries.jsonl and of link.PageWords; edits are lost, so edit the source and run task gen.
import * as z from "zod";

/** The page's rows.json: the version of the program that wrote it, each page query's rows, and what the page takes from a release's files. */
export const RowsDocument = z.strictObject({
  program: z.string(),
  released: z.boolean(),
  rows: z.strictObject({
    "rulebook": z.array(
      z.strictObject({
        "language": z.string(),
        "decision_required": z.boolean(),
        "trial_releases": z.int(),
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
    "base": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
        "fingerprint": z.string(),
      }),
    ),
    "bases": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
        "fingerprint": z.string(),
      }),
    ),
    "marks": z.array(
      z.strictObject({
        "id": z.string(),
        "mark": z.enum(["trial", "blocked", "unproven", "warns"]),
      }),
    ),
    "rule-pairs": z.array(
      z.strictObject({
        "id": z.string(),
        "number": z.int(),
        "target": z.string(),
      }),
    ),
    "rule-bindings": z.array(
      z.strictObject({
        "id": z.string(),
        "tool": z.string(),
        "key": z.string(),
        "rung": z.int(),
        "run_point": z.string(),
        "remedy": z.string(),
        "pair_path": z.string(),
        "question": z.string(),
        "proven": z.boolean(),
        "kind": z.string(),
        "value": z.string(),
      }),
    ),
    "rule-decisions": z.array(
      z.strictObject({
        "id": z.string(),
        "slug": z.string(),
        "title": z.string(),
        "who": z.string(),
        "date": z.string(),
      }),
    ),
    "rule-sources": z.array(
      z.strictObject({
        "id": z.string(),
        "slug": z.string(),
        "title": z.string(),
        "kind": z.string(),
        "locator": z.string(),
      }),
    ),
    "rule-relations": z.array(
      z.strictObject({
        "id": z.string(),
        "kind": z.string(),
        "rule": z.string(),
      }),
    ),
    "rule-replacements": z.array(
      z.strictObject({
        "id": z.string(),
        "replacement": z.string(),
      }),
    ),
    "rule-reviews": z.array(
      z.strictObject({
        "id": z.string(),
        "review_by": z.string(),
      }),
    ),
    "rule-zero-by": z.array(
      z.strictObject({
        "id": z.string(),
        "zero_by": z.string(),
      }),
    ),
    "rule-settled": z.array(
      z.strictObject({
        "id": z.string(),
      }),
    ),
    "tool-tested": z.array(
      z.strictObject({
        "tool": z.string(),
        "version": z.string(),
      }),
    ),
    "tool-adapters": z.array(
      z.strictObject({
        "tool": z.string(),
        "version": z.string(),
      }),
    ),
    "checker-tools": z.array(
      z.strictObject({
        "checker": z.string(),
        "tool": z.string(),
      }),
    ),
    "sources": z.array(
      z.strictObject({
        "slug": z.string(),
        "title": z.string(),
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
    "rules-held": z.array(
      z.strictObject({
        "id": z.string(),
      }),
    ),
    "coverage-entries": z.array(
      z.strictObject({
        "id": z.string(),
        "tool": z.string(),
        "entry": z.string(),
        "traced": z.boolean(),
      }),
    ),
    "rules-imported": z.array(
      z.strictObject({
        "id": z.string(),
      }),
    ),
    "conflicts": z.array(
      z.strictObject({
        "n": z.int(),
        "id": z.string(),
        "message": z.string(),
        "fix": z.string(),
      }),
    ),
    "rule-history": z.array(
      z.strictObject({
        "id": z.string(),
        "number": z.int(),
        "kind": z.string(),
        "made_at": z.string(),
        "who": z.string(),
        "plan": z.string(),
        "decision": z.string(),
        "status_after": z.string(),
      }),
    ),
    "rule-trials": z.array(
      z.strictObject({
        "id": z.string(),
        "version": z.string(),
      }),
    ),
    "not-checked": z.array(
      z.strictObject({
        "what": z.string(),
        "why": z.string(),
      }),
    ),
    "releases": z.array(
      z.strictObject({
        "rulebook": z.string(),
        "version": z.string(),
      }),
    ).exactOptional(),
    "rule-rulebooks": z.array(
      z.strictObject({
        "id": z.string(),
        "rulebook": z.string(),
      }),
    ).exactOptional(),
  }),
  documents: z.strictObject({
    changelog: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      version: z.string(),
      date: z.string(),
      bump: z.string(),
      entries: z.array(z.strictObject({
        entity: z.string(),
        change: z.string(),
        sentence: z.string(),
        consumer_action: z.string(),
        remedy: z.string(),
        diff: z.string(),
      })),
    })),
    health: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      name: z.string(),
      value: z.number().nullable(),
      reason: z.string(),
    })),
    proof: z.array(z.strictObject({
      binding: z.string(),
      result: z.string(),
    })),
    rule_maps: z.array(z.strictObject({
      rulebook: z.string().exactOptional(),
      toward: z.string(),
      rows: z.array(z.strictObject({
        left: z.string(),
        arrived: z.string(),
        mark: z.string(),
      })),
    })),
    presets: z.array(z.strictObject({
      tool: z.string(),
      path: z.string(),
      size: z.int(),
      hash: z.string(),
    })),
    checkers: z.array(z.strictObject({
      path: z.string(),
      size: z.int(),
      hash: z.string(),
    })),
  }),
});

export type RowsDocumentValue = z.output<typeof RowsDocument>;
