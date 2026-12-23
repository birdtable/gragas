// What the here view reads of a report is what the explorer lists
// (web.structure.11): the view is drawn over a report that records each field
// read, and a field read that the list does not name is red.
import { explorerReads, recordReads } from "@gragas/contract";
import { afterEach, describe, expect, test } from "vitest";
import cleanText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import weakenedText from "../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import { render, type Rendered } from "../../core/test/render.tsx";
import { HereRegion } from "../src/here/here.container.tsx";
import { openedFrom } from "../src/here/model/selectors.ts";

let shown: Rendered | undefined;
afterEach(() => {
  shown?.unmount();
  shown = undefined;
});

type Report = Extract<
  ReturnType<typeof openedFrom>,
  { kind: "report" }
>["value"];

function report(text: string): Report {
  const opened = openedFrom(text);
  if (opened.kind !== "report") throw new Error("the fixture is no report");
  return opened.value;
}

const listed: ReadonlySet<string> = new Set(explorerReads.report);
const unlisted = (reads: readonly string[]): string[] =>
  reads.filter((field) => !listed.has(field));

describe("the here view's reads of a report (web.structure.11)", () => {
  test.each([
    ["clean", cleanText],
    ["weakened", weakenedText],
  ])("are all listed, over the %s report", async (_, text) => {
    const recorder = recordReads(report(text));
    // The view beside rows of a release that know none of the report's rules,
    // and with no rows.
    for (const against of [
      { release: "0.0.0", rules: new Set<string>() },
      null,
    ]) {
      shown = render(
        <HereRegion
          region={{
            state: "ready",
            file: "report.json",
            value: recorder.value,
          }}
          against={against}
          onRetry={() => undefined}
        />,
      );
      await shown.settled();
      shown.unmount();
      shown = undefined;
    }
    expect(recorder.reads()).toContain("release.version");
    expect(unlisted(recorder.reads())).toEqual([]);
  });

  test("fails its plant: a field read and not listed", () => {
    const recorder = recordReads(report(weakenedText));
    // A view that read the whole report would read more than is listed.
    JSON.stringify(recorder.value);
    expect(unlisted(recorder.reads())).not.toEqual([]);
  });
});
