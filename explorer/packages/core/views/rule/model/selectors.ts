// The rule view's selectors: what one rule says, why, how it is held, how it
// is proven and how it got here, read from the page's rows. Pure, so a node test judges it: no network, no
// document, no clock. A value nothing states is a dash with its reason, never a
// blank or a zero (web.states.5). The engine says what is proven; the page
// works out none of it.
import type { Destination, RowsDocumentValue } from "../../../data/index.ts";
import { dash, dashable, type Dashable } from "../../../messages/index.ts";

export type Rows = RowsDocumentValue["rows"];
type Binding = Rows["rule-bindings"][number];

export interface BindingRow {
  readonly id: string;
  readonly tool: string;
  readonly key: string;
  /** `tool/key`, the entry the relations view is asked about. */
  readonly entry: string;
  readonly rung: number;
  readonly runPoint: string;
  readonly remedy: Dashable<string>;
  readonly pairPath: Dashable<string>;
  /** A pass the grid records for the binding, or a dash: there is none. */
  readonly proof: Dashable<"pass">;
  /** For a rung-6 binding (S51): the review question and when it applies. */
  readonly review: {
    readonly question: Dashable<string>;
    readonly applies: string;
  } | null;
  readonly destination: Destination;
}

export interface DecisionRow {
  readonly slug: string;
  readonly title: string;
  readonly who: string;
  readonly date: string;
  readonly destination: Destination;
}

export interface SourceRow {
  readonly slug: string;
  readonly title: string;
  readonly kind: string;
  readonly locator: string;
  readonly destination: Destination;
}

type Step = Rows["rule-history"][number];

/** One step of the history; null is what its line does not hold. */
export type HistoryRow = Readonly<Pick<Step, "number">> & {
  readonly [K in "kind" | "who" | "decision"]: Step[K] | null;
} & {
  readonly when: Step["made_at"] | null;
  readonly status: Step["status_after"] | null;
};

export interface RelationRow {
  readonly kind: string;
  readonly rule: string;
  readonly destination: Destination;
}

export interface RuleView {
  readonly id: string;
  readonly statement: string;
  readonly strength: string;
  readonly status: string;
  readonly standing: Rows["rules"][number]["standing"];
  readonly marks: readonly Rows["marks"][number]["mark"][];
  /** The rulebooks that hold the rule; none on the page of one rulebook. */
  readonly books: readonly string[];
  /** The anatomy: the rows state a definition and a reasoning; the rest is not on the page yet. */
  readonly anatomy: {
    readonly definition: string;
    readonly reasoning: Dashable<string>;
    readonly pros: Dashable<string>;
    readonly cons: Dashable<string>;
    readonly example: Dashable<string>;
  };
  readonly pairs: readonly {
    readonly number: number;
    readonly targetType: string;
  }[];
  readonly bindings: readonly BindingRow[];
  readonly decisions: readonly DecisionRow[];
  readonly sources: readonly SourceRow[];
  readonly relations: readonly RelationRow[];
  /** Set for a retired rule: the panel and the link to its replacement. */
  readonly retired: {
    readonly replacement: Dashable<Destination>;
  } | null;
  readonly history: readonly HistoryRow[];
  /** The relations view of this rule. */
  readonly relationsLink: Destination;
}

function bindingRow(binding: Binding): BindingRow {
  const id = `${binding.id}/${binding.tool}/${binding.key}`;
  const recorded = (text: string): Dashable<string> =>
    dashable(text === "" ? null : text, "absent.none-recorded");
  return {
    id,
    tool: binding.tool,
    key: binding.key,
    entry: `${binding.tool}/${binding.key}`,
    rung: binding.rung,
    runPoint: binding.run_point,
    remedy: recorded(binding.remedy),
    pairPath: recorded(binding.pair_path),
    proof: binding.proven
      ? { kind: "value", value: "pass" }
      : dash("absent.not-proven"),
    review:
      binding.rung === 6
        ? {
            question: recorded(binding.question),
            applies: binding.run_point,
          }
        : null,
    destination: { route: "relations", kind: "binding", id },
  };
}

/** The view of the rule `id`, in the rows' order, or null: no rule has the id. */
export function ruleView(rows: Rows, id: string): RuleView | null {
  const rule = rows.rules.find((r) => r.id === id);
  const prose = rows["rule-prose"].find((r) => r.id === id);
  if (rule === undefined || prose === undefined) return null;
  const own = <T extends { readonly id: string }>(all: readonly T[]): T[] =>
    all.filter((r) => r.id === id);
  const notOnPage = dash("absent.not-on-page");
  const replacement = own(rows["rule-replacements"])[0]?.replacement;
  return {
    id,
    statement: prose.statement,
    strength: rule.strength,
    status: rule.status,
    standing: rule.standing,
    marks: own(rows.marks).map((m) => m.mark),
    books: own(rows["rule-rulebooks"] ?? []).map((b) => b.rulebook),
    anatomy: {
      definition: prose.statement,
      reasoning: dashable(
        prose.reasoning === "" ? null : prose.reasoning,
        "absent.none-recorded",
      ),
      pros: notOnPage,
      cons: notOnPage,
      example: notOnPage,
    },
    pairs: own(rows["rule-pairs"]).map((p) => ({
      number: p.number,
      targetType: p.target,
    })),
    bindings: own(rows["rule-bindings"]).map(bindingRow),
    decisions: own(rows["rule-decisions"]).map((d) => ({
      slug: d.slug,
      title: d.title,
      who: d.who,
      date: d.date,
      destination: { route: "relations", kind: "decision", id: d.slug },
    })),
    sources: own(rows["rule-sources"]).map((source) => ({
      slug: source.slug,
      title: source.title,
      kind: source.kind,
      locator: source.locator,
      destination: { route: "relations", kind: "source", id: source.slug },
    })),
    relations: own(rows["rule-relations"]).map((r) => ({
      kind: r.kind,
      rule: r.rule,
      destination: { route: "rule", id: r.rule },
    })),
    retired:
      rule.status === "retired"
        ? {
            replacement: dashable(
              replacement === undefined
                ? null
                : ({ route: "rule", id: replacement } as const),
              "absent.none-recorded",
            ),
          }
        : null,
    history: ruleHistory(rows, id),
    relationsLink: { route: "relations", kind: "rule", id },
  };
}

/** The steps of the rule's own history, in the history's order. */
export function ruleHistory(rows: Rows, id: string): readonly HistoryRow[] {
  const held = (text: string): string | null => (text === "" ? null : text);
  return rows["rule-history"]
    .filter((h) => h.id === id)
    .map((h) => ({
      number: h.number,
      kind: held(h.kind),
      when: held(h.made_at),
      who: held(h.who),
      status: held(h.status_after),
      decision: held(h.decision),
    }));
}
