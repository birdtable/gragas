// The rule view's page in a real browser, both engines (gragas#2396): it draws
// each panel from the fixture's rows, and a retired rule says so. The links
// between a rule and its terms are followed both ways in ../linked.test.tsx.
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { rowsOf } from "./fixture.ts";
import { RuleRegion, ruleSearchSchema } from "./rule.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const region = {
  state: "ready",
  file: "rows.json",
  value: rowsOf(),
} as const;
const retry = (): void => undefined;
const draw = (id: string): ReactElement =>
  createElement(RuleRegion, {
    region,
    id,
    onRetry: retry,
  });

describe("the rule page", () => {
  test("takes no search", () => {
    expect(ruleSearchSchema.safeParse({}).success).toBe(true);
    expect(ruleSearchSchema.safeParse({ lang: "fr" }).success).toBe(false);
  });

  test("draws the panels of a rule", () => {
    shown = render(draw("go.errors.1"));
    const parts = [...shown.container.querySelectorAll("[data-part]")].map(
      (e) => e.getAttribute("data-part"),
    );
    for (const panel of [
      "rule-anatomy",
      "rule-terms",
      "rule-bindings",
      "rule-decisions",
      "rule-sources",
      "rule-history",
      "rule-relations",
    ]) {
      expect(parts).toContain(panel);
    }
    expect(shown.container.querySelector("h1")?.textContent).toBe("Rule");
    expect(shown.container.textContent).toContain(
      "Wrap an error with what was being done.",
    );
  });

  test("a step draws what its line holds and leaves out the rest", () => {
    const step = {
      id: "go.errors.1",
      kind: "",
      made_at: "",
      who: "",
      plan: "",
      decision: "",
      status_after: "",
    };
    shown = render(
      createElement(RuleRegion, {
        region: {
          ...region,
          value: {
            ...region.value,
            rows: {
              ...region.value.rows,
              "rule-history": [
                { ...step, number: 1 },
                {
                  ...step,
                  number: 2,
                  kind: "promote",
                  made_at: "2026-09-03T09:00:00Z",
                  who: "sam",
                  decision: "wrap-errors",
                  status_after: "trial",
                },
              ],
            },
          },
        },
        id: "go.errors.1",
        onRetry: retry,
      }),
    );
    expect(
      [...shown.container.querySelectorAll('[data-part="rule-step"]')].map(
        (li) => li.textContent,
      ),
    ).toEqual([
      "step 1",
      "step 2, promote, to trial, 2026-09-03T09:00:00Z, sam, decision wrap-errors",
    ]);
  });

  test("a rule with no history says so", () => {
    shown = render(
      createElement(RuleRegion, {
        region: {
          ...region,
          value: {
            ...region.value,
            rows: { ...region.value.rows, "rule-history": [] },
          },
        },
        id: "go.errors.1",
        onRetry: retry,
      }),
    );
    const history = shown.container.querySelector('[data-part="rule-history"]');
    expect(history?.textContent).toContain("No step of its history");
    expect(history?.querySelector("li")).toBeNull();
  });

  test("a rule no one goes by says so", () => {
    shown = render(draw("no.such.rule"));
    expect(shown.container.textContent).toContain(
      "No rule goes by no.such.rule",
    );
  });
});
