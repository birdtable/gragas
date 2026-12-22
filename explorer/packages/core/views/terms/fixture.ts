// The page's rows made from the fixture bundle the Go side ships, for this
// view's stories and browser tests; no hand-written document.
import { BundleDocument, parse } from "@gragas/contract";
import type * as z from "zod";
import {
  unstampedProgram,
  type LoadFailure,
  type RowsDocumentValue,
} from "../../data/index.ts";
import bundleText from "../../../../../internal/host/assets/contract/fixture/bundle.json?raw";

type Bundle = z.output<typeof BundleDocument>;

export function bundleOf(): Bundle {
  const parsed = parse(BundleDocument, JSON.parse(bundleText));
  if (parsed.status !== "ok") throw new Error("the fixture must parse");
  return parsed.value;
}

/** The rows the page's queries would give on the fixture bundle's rulebook. */
export function rowsOf(bundle: Bundle = bundleOf()): RowsDocumentValue {
  return {
    program: unstampedProgram,
    rows: {
      rulebook: [{ language: bundle.identity.language }],
      "rule-prose": bundle.rules.map((r) => ({
        id: r.id,
        statement: r.statement,
        reasoning: r.reasoning,
      })),
      terms: bundle.terms.map((t) => ({
        slug: t.slug,
        definition: t.definition,
        literal: t.literal,
      })),
    },
  };
}

/** The failure the Error and Stale stories show. */
export function snapshot(): LoadFailure {
  return { kind: "http", file: "rows.json", status: 500 };
}
