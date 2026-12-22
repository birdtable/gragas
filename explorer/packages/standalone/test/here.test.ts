// The here view in node: its selectors over the weakened
// fixture report, its one importer, and the built outputs. The standalone page
// carries it; the element and the two plugins are searched for the same marker
// by the subset builds (gate/subsets.json), so no build of theirs carries it.
import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, test } from "vitest";
import * as z from "zod";
import { hereView, openedFrom } from "../src/here/selectors.ts";
import type { ReportValue } from "@gragas/core";
import { buildPage, read } from "./page-checks.ts";

const pkg = fileURLToPath(new URL("..", import.meta.url));
const fixture = (name: string): string =>
  readFileSync(
    join(pkg, `../../../internal/host/assets/contract/fixture/${name}.json`),
    "utf8",
  );

function weakened(): ReportValue {
  const opened = openedFrom(fixture("report-weakened"));
  if (opened.kind !== "report") throw new Error("the fixture is a report");
  return opened.value;
}

describe("the here view's selectors", () => {
  test("count the four kinds from drift[] and as-set from per_rule", () => {
    const counts = hereView(weakened(), null).counts.map((c) =>
      c.kind === "count"
        ? `${c.observation} ${String(c.count)}`
        : `${c.observation} -`,
    );
    expect(counts).toEqual([
      "as-set 0",
      "tighter 0",
      "weaker 1",
      "absent 2",
      "unmapped 1",
    ]);
  });

  const asSetCount = (report: ReportValue): unknown =>
    hereView(report, null).counts.find((c) => c.observation === "as-set");

  test("count the rules per_rule reports as-set", () => {
    const report = weakened();
    const set = {
      ...report,
      sections: report.sections.map((s) => ({
        ...s,
        per_rule: s.per_rule.map((r, i) =>
          i < 2 ? { ...r, observation: "as-set" as const } : r,
        ),
      })),
    };
    expect(asSetCount(set)).toEqual({
      observation: "as-set",
      kind: "count",
      count: 2,
    });
    expect(
      hereView(set, null).sections[0]?.rules.map((r) => r.observation),
    ).toContain("as-set");
  });

  test("dash as-set only for a report with no per_rule", () => {
    const report = weakened();
    const none = {
      ...report,
      sections: report.sections.map((s) => ({ ...s, per_rule: [] })),
    };
    expect(asSetCount(none)).toEqual({ observation: "as-set", kind: "dash" });
  });

  test("read a rule value the view does not show as not observed", () => {
    const opened = openedFrom(
      fixture("report-weakened").replace(
        /"observation": "held"/,
        '"observation": "excluded"',
      ),
    );
    if (opened.kind !== "report") throw new Error("the fixture is a report");
    const shown = hereView(opened.value, null).sections.flatMap((s) =>
      s.rules.map((r) => r.observation),
    );
    const before = hereView(weakened(), null).sections.flatMap((s) =>
      s.rules.map((r) => r.observation),
    );
    expect(shown).toEqual(
      before.map((o, i) => (i === before.indexOf("held") ? "not observed" : o)),
    );
  });

  test("list every entry, the edited copy among them", () => {
    expect(hereView(weakened(), null).entries.map((e) => e.kind)).toEqual([
      "weaker",
      "absent",
      "absent",
      "unmapped",
      "edited copy",
    ]);
  });

  test("name a section only from its opt-in name, else by its manifest digest", () => {
    const report = weakened();
    expect(hereView(report, null).sections[0]?.label).toBe("go");
    const unnamed = {
      ...report,
      sections: report.sections.map((s) => ({ ...s, name: "" })),
    };
    const [section] = hereView(unnamed, null).sections;
    expect(section?.label).toBe(section?.manifest);
    expect(section?.label).toMatch(/^sha256:/);
  });

  test("mark the rows a report from another release holds that the bundle lacks", () => {
    const report = weakened();
    const rules = new Set(report.sections[0]?.per_rule.map((r) => r.rule));
    rules.delete("go.errors.1");
    const same = hereView(report, { release: report.release.version, rules });
    expect(same.otherRelease).toBeNull();
    expect(same.sections[0]?.rules.some((r) => r.otherRelease)).toBe(false);
    const other = hereView(report, { release: "1.3.0", rules });
    expect(other.otherRelease).toEqual({ report: "1.2.0", bundle: "1.3.0" });
    expect(
      other.sections[0]?.rules.filter((r) => r.otherRelease).map((r) => r.rule),
    ).toEqual(["go.errors.1"]);
  });

  test("refuse a file that is not a report", () => {
    expect(openedFrom("{").kind).toBe("not-a-report");
    expect(openedFrom(fixture("bundle")).kind).toBe("not-a-report");
  });
});

/** Why a built script does not carry the here view, or nothing when it does. */
const hereProblems = (script: string): string[] =>
  script.includes("here-entries") ? [] : ["no here view in the script"];

const SubsetsSchema = z.object({
  subsets: z.array(
    z.object({ name: z.string(), markers: z.array(z.string()).optional() }),
  ),
});

describe("the here view's builds", () => {
  test("the standalone page carries it (and the check fails on a script without it)", async () => {
    const out = await buildPage();
    expect(hereProblems(read(out, "explorer.js"))).toEqual([]);
    expect(hereProblems("const view = 1;")).not.toEqual([]);
  }, 120_000);

  test("the element and both plugins are searched for it by their subset builds", () => {
    const subsets = SubsetsSchema.parse(
      JSON.parse(readFileSync(join(pkg, "../../../gate/subsets.json"), "utf8")),
    );
    const searched = subsets.subsets
      .filter((s) => s.markers?.includes("here-entries") === true)
      .map((s) => s.name);
    expect(searched).toEqual(["element", "plugin-docs", "plugin-portal"]);
  });

  // compose.ts holds the here row; the iframe build swaps it for
  // compose-embed.ts, which imports none of the view (embed-plugin.ts).
  test("compose.ts is the one file of the shell that imports it", () => {
    const src = join(pkg, "src");
    const importers = readdirSync(src, { recursive: true })
      .map(String)
      .filter((f) => /\.tsx?$/.test(f) && relative("here", f).startsWith(".."))
      .filter((f) =>
        /from\s+"[^"]*\/here\/[^"]*"/.test(readFileSync(join(src, f), "utf8")),
      );
    expect(importers).toEqual(["compose.ts"]);
  });
});
