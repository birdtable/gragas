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
        standing: r.standing,
      })),
      parts: bundle.structure.layers.flatMap((l) =>
        bundle.structure.parts
          .filter((p) => p.layer === l.slug)
          .sort((a, b) => a.order - b.order)
          .map((p) => ({ slug: p.slug, name: p.name, layer: l.name })),
      ),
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
      identity: [
        {
          name: bundle.identity.name,
          version: bundle.identity.version,
          kind: bundle.identity.kind,
          contribution: bundle.identity.governance.contribution,
          decision_required: bundle.identity.governance.decision_required,
          trial_releases: bundle.identity.governance.trial_releases,
          review_days: bundle.identity.governance.review_days,
          licence_rules: bundle.identity.licences.rules ?? "",
          licence_checker_code: bundle.identity.licences.checker_code,
          licence_presets: bundle.identity.licences.presets,
        },
      ],
      extends:
        bundle.identity.extends === null
          ? []
          : [
              {
                rulebook: bundle.identity.extends.rulebook,
                version: bundle.identity.extends.version,
              },
            ],
      imports: bundle.identity.imports.map((i) => ({
        rulebook: i.rulebook,
        version: i.version,
        content_hash: i.content_hash,
      })),
      "import-parts": bundle.identity.imports.flatMap((i) =>
        i.parts.map((part) => ({ rulebook: i.rulebook, part })),
      ),
      sources: bundle.sources.map((s) => ({ slug: s.slug, title: s.title })),
      "rule-sources": bundle.rules.flatMap((r) =>
        r.sources.map((source) => ({ id: r.id, source })),
      ),
      "rule-parts": bundle.rules.flatMap((r) =>
        r.scope.parts.map((part) => ({ id: r.id, part })),
      ),
      bindings: bundle.bindings.map((b) => ({
        id: b.rule,
        tool: b.tool,
        entry: b.key,
      })),
      decisions: bundle.decisions.map((d) => ({
        slug: d.slug,
        title: d.title,
      })),
      "decision-cites": bundle.decisions.flatMap((d) =>
        [
          { kind: "source", refs: d.cites.sources },
          { kind: "rule", refs: d.cites.rules },
          { kind: "tool-entry", refs: d.cites.bindings },
        ].flatMap(({ kind, refs }) =>
          refs.map((ref) => ({ id: d.slug, kind, ref })),
        ),
      ),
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
