// The rule view's page in a real browser, both engines (gragas#2396): it draws
// each panel from the fixture's rows, and a retired rule says so. The links
// between a rule and its terms are followed both ways in ../linked.test.tsx.
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { render, type Rendered } from "../../test/render.tsx";
import { bundleOf, rowsOf } from "./fixture.ts";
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
    history: bundleOf().history,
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

  test("a rule no one goes by says so", () => {
    shown = render(draw("no.such.rule"));
    expect(shown.container.textContent).toContain(
      "No rule goes by no.such.rule",
    );
  });
});
