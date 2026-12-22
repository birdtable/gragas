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
    released: bundle.released,
    documents: {
      changelog: [...new Set(bundle.changelog.map((e) => e.release))].map(
        (version) => {
          const own = bundle.changelog.filter((e) => e.release === version);
          return {
            version,
            date: own.find((e) => e.date !== null)?.date ?? "",
            bump: own.find((e) => e.bump !== null)?.bump ?? "",
            entries: own.map((e) => ({
              entity: e.entity,
              change: e.change,
              sentence: e.sentence,
              consumer_action: e.consumer_action,
              remedy: e.remedy,
              diff: e.diff ?? "",
            })),
          };
        },
      ),
      health: bundle.health.numbers.map((n) => ({
        name: n.name,
        value: n.value,
        reason: n.reason ?? "",
      })),
      proof: bundle.proof_grid.map((p) => ({
        binding: p.binding,
        result: p.result,
      })),
      rule_maps: bundle.rule_map.map((map) => ({
        toward: map.rulebook,
        rows: map.rows.map((r) => ({
          left: r.left ?? "",
          arrived: r.arrived ?? "",
          mark: r.mark,
        })),
      })),
      presets: bundle.presets.map((p) => ({
        tool: p.tool,
        path: `presets/${p.tool}/${p.name}`,
        size: 0,
        hash: p.digest,
      })),
      checkers: [],
    },
    rows: {
      rulebook: [
        {
          language: bundle.identity.language,
          decision_required: bundle.identity.governance.decision_required,
          trial_releases: bundle.identity.governance.trial_releases,
        },
      ],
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
      "rule-pairs": bundle.rules.flatMap((r) =>
        r.pairs.map((p) => ({
          id: r.id,
          number: p.number,
          target: p.target_type,
        })),
      ),
      "rule-bindings": bundle.rules.flatMap((r) =>
        bundle.bindings
          .filter((b) => b.rule === r.id)
          .map((b) => ({
            id: r.id,
            tool: b.tool,
            key: b.key,
            rung: b.rung,
            run_point: b.run_point,
            remedy: b.remedy,
            pair_path: b.pair_path,
            question:
              b.rung === 6 && typeof b.value === "string" ? b.value : "",
            proven: b.proof?.result === "pass",
            kind: b.target_type,
            value:
              b.value === undefined || b.value === null
                ? ""
                : JSON.stringify(b.value),
          })),
      ),
      "rule-decisions": bundle.rules.flatMap((r) =>
        bundle.decisions
          .filter((d) => d.cites.rules.includes(r.id))
          .map((d) => ({
            id: r.id,
            slug: d.slug,
            title: d.title,
            who: d.who,
            date: d.date,
          })),
      ),
      "rule-sources": bundle.rules.flatMap((r) =>
        r.sources.flatMap((slug) =>
          bundle.sources
            .filter((s) => s.slug === slug)
            .map((s) => ({
              id: r.id,
              slug,
              title: s.title,
              kind: s.kind,
              locator: s.locator,
            })),
        ),
      ),
      "rule-relations": bundle.rules.flatMap((r) =>
        r.relations.map((l) => ({ id: r.id, kind: l.kind, rule: l.rule })),
      ),
      "rule-replacements": bundle.rules.flatMap((r) =>
        r.status === "retired" && r.replaced_by !== null
          ? [{ id: r.id, replacement: r.replaced_by }]
          : [],
      ),
      "rule-reviews": bundle.rules.flatMap((r) =>
        r.review_by === null ? [] : [{ id: r.id, review_by: r.review_by }],
      ),
      "rule-zero-by": bundle.rules.flatMap((r) =>
        r.zero_by === null ? [] : [{ id: r.id, zero_by: r.zero_by }],
      ),
      "rule-settled": bundle.rules.flatMap((r) =>
        r.reasoning_decision === null ? [] : [{ id: r.id }],
      ),
      "tool-tested": bundle.tested_set.tools.map((t) => ({
        tool: t.tool,
        version: t.version,
      })),
      "tool-adapters": bundle.tested_set.adapters.map((a) => ({
        tool: a.adapter,
        version: a.version,
      })),
      "checker-tools": bundle.checker_code.map((c) => ({
        checker: c.name,
        tool: c.tool,
      })),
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
      "rule-parts": bundle.rules.flatMap((r) =>
        r.scope.parts.map((part) => ({ id: r.id, part })),
      ),
      bindings: bundle.bindings.map((b) => ({
        id: b.rule,
        tool: b.tool,
        entry: b.key,
      })),
      "rules-held": bundle.coverage.rules_to_bindings.map((id) => ({ id })),
      "coverage-entries": bundle.bindings
        .filter((b) => b.severity !== "off")
        .map((b) => ({
          id: b.rule,
          tool: b.tool,
          entry: b.key,
          traced: bundle.coverage.bindings_to_rules.includes(
            `${b.tool}/${b.key}`,
          ),
        })),
      "rules-imported": bundle.rules
        .filter((r) => r.origin === "imported")
        .map((r) => ({ id: r.id })),
      conflicts: bundle.conflicts
        .filter((c) => c.kind === "conflict")
        .flatMap((c, i) =>
          c.rule === null
            ? []
            : [{ n: i + 1, id: c.rule, message: c.message, fix: c.fix }],
        ),
      "rule-history": bundle.history
        .filter((h) => h.entity.startsWith("rule:"))
        .map((h) => ({
          id: h.entity.slice("rule:".length),
          number: h.number,
          kind: h.kind,
          made_at: h.when,
          who: h.who,
          plan: h.plan,
          decision: h.decision ?? "",
          status_after: h.status ?? "",
        })),
      "not-checked": [],
      "rule-trials": bundle.rules.flatMap((r) =>
        r.trial_shipped.map((version) => ({ id: r.id, version })),
      ),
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
