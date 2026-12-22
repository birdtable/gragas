// The fixture bundle the Go side ships, parsed, and the page's rows made from
// it, for stories and browser tests; no hand-written document.
import { BundleDocument, parse } from "@gragas/contract";
import type * as z from "zod";
import { unstampedProgram, type RowsDocumentValue } from "../data/index.ts";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";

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
      standing: bundle.rules.map((r) => ({
        id: r.id,
        standing: r.standing,
      })),
      marks: bundle.rules.flatMap((r) =>
        r.marks.map((mark) => ({ id: r.id, mark })),
      ),
      "rule-kinds": bundle.rules.flatMap((r) =>
        r.scope.kinds.map((kind) => ({ id: r.id, kind })),
      ),
      kinds: bundle.structure.kinds.map((k) => ({ slug: k.slug })),
    },
  };
}
