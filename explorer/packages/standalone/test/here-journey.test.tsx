// The here view through the shell in a real browser, with
// the fixture release and the weakened fixture report inlined as the page's
// blocks: the observation counts, the `<` row, the waiver's age, a report from
// another release, a section the report does not name, the no-report state and
// a file that is not a report. A console error or an unhandled rejection fails it.
import {
  documentBlocks,
  type DataSource,
  type ReportValue,
} from "@gragas/core";
import { userEvent } from "vitest/browser";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
// The release's own file, which the page must refuse as no report.
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import reportText from "../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import { rowsOf } from "../../core/test/rows.ts";
import { HereRegion } from "../src/here/here.container.tsx";
import { openedFrom } from "../src/here/model/selectors.ts";
import { mount, unmount } from "./app.tsx";
import type { ReactElement } from "react";
import type { Root } from "react-dom/client";
import { rootIn } from "../../core/test/root.ts";

const blocks: HTMLScriptElement[] = [];
const rejections: unknown[] = [];
const onRejection = (e: PromiseRejectionEvent): void => {
  rejections.push(e.reason);
};

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

let root: Root | undefined;
let host: HTMLElement | undefined;

/** One region alone, with no app around it. */
function show(element: ReactElement): void {
  host = document.createElement("div");
  document.body.append(host);
  root = rootIn(host, element);
}

function open(report: string = reportText): void {
  inline("rows.json", JSON.stringify(rowsOf()));
  inline("report.json", report);
  window.location.hash = "#/here";
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  mount({ source });
}

function close(): void {
  unmount();
  for (const b of blocks.splice(0)) b.remove();
}

/** The weakened report with some of its fields changed. */
function changed(edit: (report: ReportValue) => ReportValue): string {
  const opened = openedFrom(reportText);
  if (opened.kind !== "report") throw new Error("the fixture is a report");
  return JSON.stringify(edit(opened.value));
}

let errors: ReturnType<typeof vi.spyOn>;
beforeEach(() => {
  errors = vi.spyOn(console, "error");
  window.addEventListener("unhandledrejection", onRejection);
});
afterEach(() => {
  root?.unmount();
  host?.remove();
  root = undefined;
  host = undefined;
  close();
  window.location.hash = "";
  window.removeEventListener("unhandledrejection", onRejection);
  errors.mockRestore();
  rejections.length = 0;
  delete document.documentElement.dataset["theme"];
});

const text = (selector: string): string[] =>
  [...document.querySelectorAll(selector)].map((e) => e.textContent ?? "");
const ready = (): string | undefined =>
  document.querySelector<HTMLElement>('[data-view="here"]')?.dataset["state"];

for (const theme of ["light", "dark"] as const) {
  describe(`in ${theme}`, () => {
    test("shows the counts, the < row and the waiver's age, and survives a reload", async () => {
      document.documentElement.dataset["theme"] = theme;
      open();
      await expect.poll(ready).toBe("ready");
      expect(document.querySelector("main h1")?.textContent).toBe("Here");

      const counts = text('[data-part="here-counts"] li');
      expect(counts.find((c) => c.includes("weaker"))).toMatch(
        /<\s*weaker\s*1/,
      );
      expect(counts).toHaveLength(5);
      expect(counts.find((c) => c.includes("as-set"))).toMatch(
        /=\s*as-set\s*0/,
      );

      const weaker = document.querySelector(
        '[data-part="here-entry"][data-kind="weaker"]',
      );
      expect(weaker?.textContent).toMatch(/errorlint\s*<\s*weaker/);
      expect(text('[data-part="here-entry"]')).toContain(
        ".gragas/presets/stylelint/base.json edited copy",
      );
      expect(text('[data-part="here-waiver"]')).toEqual([
        "w-old-b on go.errors.1, 104 days old, expires 2026-10-01",
      ]);
      expect(text('[data-part="here-rule"]').join("\n")).toContain(
        "from layer go, decision wrap-errors",
      );
      expect(
        document.querySelector('[data-part="here-other-release"]'),
      ).toBeNull();

      close();
      open();
      await expect.poll(ready).toBe("ready");
      expect(window.location.hash).toBe("#/here");
      expect(errors).not.toHaveBeenCalled();
      expect(rejections).toEqual([]);
    });
  });
}

test("a report from another release has a banner and a mark on each row the rulebook lacks", async () => {
  open(
    changed((r) => ({
      ...r,
      release: { ...r.release, version: "1.1.0" },
      sections: r.sections.map((s) => ({
        ...s,
        per_rule: s.per_rule.map((p) =>
          p.rule === "go.errors.3" ? { ...p, rule: "go.errors.9" } : p,
        ),
      })),
    })),
  );
  await expect.poll(ready).toBe("ready");
  expect(
    document.querySelector('[data-view="here"] [data-part="banner"]')
      ?.textContent,
  ).toContain("The report is from release 1.1.0; the rulebook is 1.2.0.");
  const marked = [
    ...document.querySelectorAll('[data-part="here-rule"]'),
  ].filter((r) => r.querySelector('[data-part="here-other-release"]') !== null);
  expect(
    marked.map((r) => r.querySelector(".gr-here-id")?.textContent),
  ).toEqual(["go.errors.9"]);
});

test("as-set rules are counted and named, and no per_rule keeps the dash", async () => {
  open(
    changed((r) => ({
      ...r,
      sections: r.sections.map((s) => ({
        ...s,
        per_rule: s.per_rule.map((p) => ({
          ...p,
          observation: "as-set" as const,
        })),
      })),
    })),
  );
  await expect.poll(ready).toBe("ready");
  const rows = document.querySelectorAll('[data-part="here-rule"]');
  expect(rows.length).toBeGreaterThan(0);
  expect(rows[0]?.textContent).toContain("as-set");
  const asSet = (): Element | null =>
    document.querySelector(
      '[data-part="here-counts"] [data-observation="as-set"]',
    );
  expect(asSet()?.textContent).toContain(String(rows.length));

  close();
  open(
    changed((r) => ({
      ...r,
      sections: r.sections.map((s) => ({ ...s, per_rule: [] })),
    })),
  );
  await expect.poll(ready).toBe("ready");
  expect(asSet()?.querySelector('[data-part="dash"]')).not.toBeNull();
});

test("a section the report does not name shows its digest, never a name", async () => {
  open(
    changed((r) => ({
      ...r,
      sections: r.sections.map((s) => ({ ...s, name: "" })),
    })),
  );
  await expect.poll(ready).toBe("ready");
  const heading = text('[data-part="here-rules"] h2')[0] ?? "";
  expect(heading).toMatch(/^Rules in section sha256:[0-9a-f]{64}$/);
  expect(
    document.querySelector('[data-view="here"]')?.textContent,
  ).not.toContain("section go");
});

test("with no report, it says how to make one and offers to open a file", async () => {
  show(
    <HereRegion
      region={{
        state: "empty",
        file: "report.json",
        why: "missing",
        retry: true,
      }}
      against={null}
      onRetry={() => undefined}
    />,
  );
  await expect
    .poll(() => document.querySelector('[data-part="here-empty"]')?.textContent)
    .toBe(
      "no report; run report in a project and point here at the file (.gragas/report.json).",
    );
  expect(
    document.querySelector('[data-part="here-open"]')?.textContent,
  ).toContain("Open a report file");
});

test("a file that is not a report is refused, and a report file is shown", async () => {
  show(
    <HereRegion
      region={{
        state: "empty",
        file: "report.json",
        why: "missing",
        retry: true,
      }}
      against={null}
      onRetry={() => undefined}
    />,
  );
  const input = (): HTMLInputElement => {
    const found = document.querySelector<HTMLInputElement>(
      '[data-part="here-open"] input',
    );
    if (found === null) throw new Error("no file input");
    return found;
  };
  await expect
    .poll(() => document.querySelector('[data-part="here-open"] input'))
    .not.toBeNull();
  await userEvent.upload(
    input(),
    new File([bundleText], "bundle.json", { type: "application/json" }),
  );
  await expect
    .poll(() => document.querySelector('[data-part="here-error"]')?.textContent)
    .toBe("This file is not a gragas report.");
  await userEvent.upload(
    input(),
    new File([reportText], "report.json", { type: "application/json" }),
  );
  await expect.poll(ready).toBe("ready");
  expect(document.querySelector('[data-part="here-error"]')).toBeNull();
});
