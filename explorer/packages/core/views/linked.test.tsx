// Two views linked both ways, in a real browser, both engines: each term a
// rule uses links to its entry in the terms view, and that entry links back
// to the rule (gragas#1685, line 1). A journey across two views lives here,
// beside them, since no view imports another (arch.ports.8).
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { termsUsedBy } from "../selectors/index.ts";
import { render, type Rendered } from "../test/render.tsx";
import { RuleRegion, termHref } from "./rule/rule.tsx";
import { bundleOf } from "./terms/fixture.ts";
import { rowsOf } from "./terms/fixture.ts";
import { termsSearchSchema, TermsRegion } from "./terms/terms.tsx";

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
  createElement(RuleRegion, { region, id, onRetry: retry });

describe("a term and a rule, linked both ways", () => {
  const bundle = bundleOf();
  const rule = bundle.rules.find(
    (r) => termsUsedBy(rowsOf(bundle).rows, r.id).length > 0,
  );

  test("the fixture has a rule that uses a term", () => {
    expect(rule).toBeDefined();
  });

  test("each term a rule uses links to its entry, and that entry links back", () => {
    if (rule === undefined) throw new Error("no rule uses a term");
    shown = render(draw(rule.id));
    const links = [
      ...shown.container.querySelectorAll('[data-part="rule-term"] a'),
    ].map((a) => a.getAttribute("href"));
    expect(links).toEqual(
      termsUsedBy(rowsOf(bundle).rows, rule.id).map(termHref),
    );
    shown.unmount();

    for (const link of links) {
      const query = new URLSearchParams((link ?? "").split("?")[1]);
      const search = termsSearchSchema.parse(Object.fromEntries(query));
      expect(search.term).toBeDefined();
      shown = render(
        createElement(TermsRegion, {
          region: { state: "ready", file: "rows.json", value: rowsOf(bundle) },
          focus: search.term,
          onRetry: retry,
        }),
      );
      const entry = shown.container.querySelector(
        `#term-${CSS.escape(search.term ?? "")}`,
      );
      expect(entry?.getAttribute("data-focused")).toBe("true");
      expect(
        entry?.querySelector(
          `a[href="#/rules/${encodeURIComponent(rule.id)}"]`,
        ),
      ).not.toBeNull();
      shown.unmount();
    }
    shown = undefined;
  });
});
