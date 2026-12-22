// A release nothing was proven for, its proof grid with no cell, in a real
// browser: what the health, rules, rule and attention views say of it. The
// rows are the program's own, held to what it writes by
// cmd/gragas/page_empty_grid_test.go. A journey across views lives here,
// beside them, since no view imports another (arch.ports.8).
import { createElement, type ReactElement } from "react";
import { afterEach, describe, expect, test } from "vitest";
import { RowsDocument } from "../data/index.ts";
import text from "../test/fixtures/empty-grid-rows.txt?raw";
import { render, type Rendered } from "../test/render.tsx";
import { AttentionRegion } from "./attention/attention.tsx";
import { HealthRegion } from "./health/health.tsx";
import { RuleRegion } from "./rule/rule.tsx";
import { RulesView } from "./rules/rules-view.tsx";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

const page = RowsDocument.parse(JSON.parse(text));
const file = "rows.json";
const never = (): void => undefined;

/** The one rule of the rows a tool's binding holds. */
const rule = "base.general.2";

const drawn = (element: ReactElement): HTMLElement => {
  shown = render(element);
  return shown.container;
};

describe("a release with an empty proof grid", () => {
  test("has no cell, and a binding that nothing proved", () => {
    expect(page.documents.proof).toEqual([]);
    expect(page.rows["rule-bindings"].map((b) => [b.id, b.proven])).toEqual([
      [rule, false],
    ]);
  });

  test("health gives the pass rate as a dash, and counts nothing", () => {
    const container = drawn(
      createElement(HealthRegion, {
        region: { state: "ready", file, value: page },
        onRetry: never,
      }),
    );
    const tile = [
      ...container.querySelectorAll('[data-part="health-tile"]'),
    ].find((t) => t.textContent.includes("Proof pass rate"));
    expect(
      tile?.querySelector('[data-part="dash"]')?.getAttribute("title"),
    ).toBe("no proof ran");
    expect(tile?.textContent).toContain("none recorded");
    expect(tile?.textContent).not.toContain("0 of 0");
  });

  test("the rules list says planned and unproven, never enforced", () => {
    const container = drawn(
      createElement(RulesView, {
        region: { state: "ready", file, value: page.rows },
        filters: {},
        onFilters: never,
        onRetry: never,
      }),
    );
    const row = container.querySelector(`a[href$="${rule}"]`)?.closest("tr");
    expect(row?.textContent).toContain("planned");
    expect(row?.textContent).toContain("unproven");
    expect(row?.textContent).not.toContain("enforced");
  });

  test("the rule's page says planned, with a dash for its proof", () => {
    const container = drawn(
      createElement(RuleRegion, {
        region: { state: "ready", file, value: page },
        id: rule,
        onRetry: never,
      }),
    );
    const standing = container.querySelector('[data-part="rule-standing"]');
    // The words a reader meets, the symbols apart.
    const words = [
      ...(standing?.querySelectorAll(".gr-status-word") ?? []),
    ].map((w) => w.textContent);
    expect(words).toEqual(["planned", "unproven"]);
    const proof = [
      ...container.querySelectorAll('[data-part="rule-binding"] dt'),
    ].find((dt) => dt.textContent === "Proof");
    expect(
      proof?.nextElementSibling?.querySelector('[data-part="dash"]'),
    ).not.toBeNull();
    expect(container.textContent).not.toContain("enforced");
  });

  test("attention lists the rule as an unproven binding", () => {
    const container = drawn(
      createElement(AttentionRegion, {
        region: {
          state: "ready",
          file,
          value: page,
        },
        today: "2026-11-22",
        filters: {},
        onRetry: never,
      }),
    );
    const unproven = container.querySelector(
      '[data-part="attention-group"][data-kind="unproven"]',
    );
    expect(unproven?.textContent).toContain(rule);
  });
});
