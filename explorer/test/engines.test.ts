// The engine list the browser tests run in (test/engines.ts): unset is both
// engines, a comma list is those it names, and a name that is not an engine,
// or an empty list, is refused by name, so a run never tests in fewer engines
// than meant. Risk: a misspelt GRAGAS_BROWSER_ENGINES that runs no engine, or
// one alone, and passes.
import { describe, expect, it } from "vitest";
import { enginesFrom, known } from "./engines.ts";

describe("the browser engines", () => {
  it("are both when GRAGAS_BROWSER_ENGINES is unset", () => {
    expect(enginesFrom(undefined)).toEqual([...known]);
  });

  it("are those a comma list names, once each", () => {
    expect(enginesFrom("chromium")).toEqual(["chromium"]);
    expect(enginesFrom("webkit, chromium,webkit")).toEqual([
      "webkit",
      "chromium",
    ]);
  });

  it.each(["firefox", "Chromium", "chromium,safari", "", ","])(
    "refuse %j, naming it",
    (value) => {
      expect(() => enginesFrom(value)).toThrow(
        `GRAGAS_BROWSER_ENGINES=${JSON.stringify(value)}`,
      );
    },
  );
});
