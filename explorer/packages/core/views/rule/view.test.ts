// The rule view's selectors over the fixture's rows, in node: the rule's
// standing, its binding rows with what is proven, the rung-6 question, the
// retired panel, the history and the figures the Markdown page states.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { FieldListSchema, recordReads, unlisted } from "@gragas/contract";
import { describe, expect, it } from "vitest";
import { defaultMessages } from "../../messages/index.ts";
import { bundleOf, rowsOf } from "../../test/rows.ts";
import {
  ruleHistory,
  ruleView,
  type RuleView,
  type Rows,
} from "./selectors.ts";

function found(rows: Rows, id: string): RuleView {
  const view = ruleView(rows, id);
  if (view === null) throw new Error(`${id} is missing`);
  return view;
}

const bundle = bundleOf();
const rows = rowsOf(bundle).rows;

describe("a rule of the fixture's rows", () => {
  const view = found(rows, "go.errors.1");

  it("shows its statement, strength, status, standing and marks", () => {
    expect(view).toMatchObject({
      id: "go.errors.1",
      statement: "Wrap an error with what was being done.",
      strength: "must",
      status: "active",
      standing: "enforced",
      marks: ["blocked"],
    });
    expect(view.anatomy.definition).toBe(view.statement);
    expect(view.anatomy.reasoning).toEqual({
      kind: "value",
      value: "An error says what failed and what was being done.",
    });
  });

  it("draws the anatomy the rows have no column for as a dash with its reason", () => {
    for (const part of ["pros", "cons", "example"] as const) {
      expect(view.anatomy[part]).toEqual({
        kind: "dash",
        reason: "absent.not-on-page",
      });
    }
    const keys: readonly string[] = Object.keys(defaultMessages);
    expect(keys).toContain("absent.not-on-page");
  });

  it("lists each binding with the pass the engine records for it", () => {
    expect(view.bindings.map((b) => b.entry)).toEqual([
      "golangci-lint/wrapcheck",
      "golangci-lint/errorlint",
    ]);
    const wrapcheck = view.bindings[0];
    expect(wrapcheck).toMatchObject({
      id: "go.errors.1/golangci-lint/wrapcheck",
      rung: 1,
      runPoint: "push",
      remedy: {
        kind: "value",
        value: "Wrap the error with fmt.Errorf and %w.",
      },
      pairPath: { kind: "value", value: "pkg/a.go" },
      proof: { kind: "value", value: "pass" },
      review: null,
    });
    expect(wrapcheck?.destination).toEqual({
      route: "relations",
      kind: "binding",
      id: "go.errors.1/golangci-lint/wrapcheck",
    });
    expect(view.bindings[1]?.remedy).toEqual({
      kind: "dash",
      reason: "absent.none-recorded",
    });
  });

  it("shows a binding with no recorded pass as a dash, never as a pass", () => {
    expect(found(rows, "base.errors.1").bindings[0]?.proof).toEqual({
      kind: "dash",
      reason: "absent.not-proven",
    });
  });

  it("lists the decisions that cite it, the sources it rests on and its links", () => {
    expect(view.decisions.map((d) => d.slug)).toEqual([
      "wrap-errors",
      "wrap-errors-again",
    ]);
    expect(view.sources.map((s) => s.slug)).toEqual([
      "effective-go",
      "tool-manual",
      "error-study",
    ]);
    expect(view.relations.map((r) => `${r.kind} ${r.rule}`)).toEqual([
      "see-also go.layout.1",
      "conflicts-with go.layout.2",
      "see-also base.errors.1",
      "refines go.errors.2",
    ]);
    expect(view.relationsLink).toEqual({
      route: "relations",
      kind: "rule",
      id: "go.errors.1",
    });
  });

  it("tells the history in order with who, when and the plan digest", () => {
    const history = ruleHistory(bundle.history, "go.errors.1");
    expect(history.map((h) => [h.kind, h.decision])).toEqual([
      ["init", { kind: "dash", reason: "absent.none-recorded" }],
      ["promote", { kind: "value", value: "wrap-errors" }],
      ["promote", { kind: "value", value: "wrap-errors-again" }],
    ]);
    // The status each step moved to is in an untyped record: a dash until the contract types it
    // (contract gap 2).
    for (const h of history) {
      expect(h.status).toEqual({
        kind: "dash",
        reason: "absent.not-in-bundle",
      });
    }
    for (const h of history) {
      expect(h.who).toBe("alex");
      expect(h.plan).toMatch(/^sha256:[0-9a-f]{64}$/);
      expect(h.when).toMatch(/^2026-/);
    }
    expect(history.map((h) => h.number)).toEqual([1, 2, 5]);
  });
});

describe("a rung-6 binding", () => {
  it("shows its review question and when it applies, and no pass", () => {
    const row = found(rows, "go.layout.1").bindings[0];
    expect(row?.review).toEqual({
      question: { kind: "value", value: "a person looks" },
      applies: "review",
    });
    expect(row?.proof).toEqual({ kind: "dash", reason: "absent.not-proven" });
  });

  it("shows a dash for a question the binding does not carry", () => {
    const changed: Rows = {
      ...rows,
      "rule-bindings": rows["rule-bindings"].map((b) => ({
        ...b,
        question: "",
      })),
    };
    expect(found(changed, "go.layout.1").bindings[0]?.review?.question).toEqual(
      { kind: "dash", reason: "absent.none-recorded" },
    );
  });
});

describe("a retired rule and a stranger", () => {
  it("shows the retired panel and links its replacement", () => {
    const view = found(rows, "base.naming.2");
    expect(view.status).toBe("retired");
    expect(view.retired).toEqual({
      replacement: {
        kind: "value",
        value: { route: "rule", id: "base.naming.1" },
      },
    });
    expect(found(rows, "go.errors.1").retired).toBeNull();
  });

  it("has no view for an id no rule has, an earlier id among them", () => {
    expect(ruleView(rows, "go.errs.1")).toBeNull();
    expect(ruleView(rows, "no.such.1")).toBeNull();
  });
});

describe("the Markdown page of the same fixture", () => {
  it("states the figures the view shows", () => {
    const page = readFileSync(
      fileURLToPath(
        new URL(
          "../../../../../internal/host/assets/contract/fixture/pages/go/errors.md",
          import.meta.url,
        ),
      ),
      "utf8",
    );
    const lines = [
      ...page.matchAll(
        /^\| (go\.errors\.\d) \| ([^|]+) \| (\w+) \| ([^|]+) \|$/gm,
      ),
    ];
    expect(lines.map((m) => m[1])).toEqual([
      "go.errors.1",
      "go.errors.2",
      "go.errors.3",
    ]);
    for (const m of lines) {
      const view = found(rows, m[1] ?? "");
      expect([
        view.statement,
        view.strength,
        [view.standing, ...view.marks].join(", "),
      ]).toEqual([(m[2] ?? "").trim(), m[3], (m[4] ?? "").trim()]);
    }
  });
});

describe("what the view reads of the bundle", () => {
  it("is the history alone, as the consumer-driven field list has it", () => {
    const recorder = recordReads(bundle);
    for (const rule of rows.rules) {
      ruleHistory(recorder.value.history, rule.id);
    }
    const reads = recorder.reads();
    expect(reads.filter((f) => !f.startsWith("history"))).toEqual([]);
    const list = FieldListSchema.parse(
      JSON.parse(
        readFileSync(
          fileURLToPath(
            new URL("../../../../contract/fields.json", import.meta.url),
          ),
          "utf8",
        ),
      ),
    );
    expect(unlisted(list, "rule", "bundle", reads)).toEqual([]);
  });
});
