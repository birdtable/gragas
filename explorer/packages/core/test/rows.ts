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
      rules: bundle.rules.map((r) => ({
        id: r.id,
        strength: r.strength,
        status: r.status,
      })),
      parts: bundle.structure.parts.map((p) => ({
        slug: p.slug,
        name: p.name,
        layer:
          bundle.structure.layers.find((l) => l.slug === p.layer)?.name ?? "",
        place: p.order,
      })),
      "rule-tools": bundle.rules.flatMap((r) => {
        const held = bundle.bindings.filter((b) => b.rule === r.id);
        return [...new Set(held.map((b) => b.tool))].map((tool) => {
          const own = held.filter((b) => b.tool === tool);
          return {
            id: r.id,
            tool,
            rung: Math.max(...own.map((b) => b.rung)),
            fix: own.some((b) => b.remedy !== ""),
          };
        });
      }),
      "rule-owners": bundle.rules.flatMap((r) =>
        r.owner === "" ? [] : [{ id: r.id, owner: r.owner }],
      ),
    },
  };
}
