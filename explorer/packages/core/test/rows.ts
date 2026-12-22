// The fixture bundle the Go side ships, parsed, the page's rows made from it,
// and the two as the documents a test host serves; no hand-written document.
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

/**
 * The documents a test host serves or inlines beside its report: the bundle,
 * and the page's rows. A test takes both from here, so a view that moves to
 * rows finds them in every host. A `bundle` the reader refuses goes out as it
 * is, with the fixture's rows.
 */
export function fixtureDocuments(
  bundle: string = bundleText,
): readonly Readonly<{ file: string; text: string }>[] {
  const parsed = parse(BundleDocument, JSON.parse(bundle));
  const rows = rowsOf(parsed.status === "ok" ? parsed.value : bundleOf());
  return [
    { file: "bundle.json", text: bundle },
    { file: "rows.json", text: JSON.stringify(rows) },
  ];
}
