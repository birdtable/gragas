// What the contract asks of `parse`: the fixture documents parse, a minor's extra
// field is tolerated and a removed required field is not, a major
// other than this reader's returns not-ready (naming both versions), and a document with no usable version is an error value.
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { fixtureDocuments } from "../src/fixtures/index.js";
import {
  CONTRACT_VERSION,
  ChangelogDocument,
  RuleMap,
  ReportDocument,
  SarifDocument,
  documentNames,
  parse,
} from "../src/main.js";

const fixtures = fixtureDocuments();

function fixture(name: string): Record<string, unknown> {
  const document = fixtures.get(name);
  if (
    typeof document !== "object" ||
    document === null ||
    Array.isArray(document)
  ) {
    throw new Error(`fixture ${name} is not a document`);
  }
  return Object.fromEntries(Object.entries(document));
}

describe("the fixture documents", () => {
  it("parse: both reports, the changelog and the rule map", () => {
    for (const name of ["report-clean", "report-weakened"]) {
      expect(parse(ReportDocument, fixture(name)).status).toBe("ok");
    }
    const changelog = parse(ChangelogDocument, fixture("changelog"));
    expect(changelog.status).toBe("ok");
    if (changelog.status !== "ok") return;
    expect(changelog.contract).toBe(CONTRACT_VERSION);
    // the release's bundle.json holds the rule map; the package reads it from there
    const maps = fixture("bundle")["rule_map"];
    if (!Array.isArray(maps)) throw new Error("no rule map");
    expect(maps.length).toBeGreaterThan(0);
    for (const map of maps) {
      expect(RuleMap.safeParse(map).success).toBe(true);
    }
  });
});

describe("a minor's added fields", () => {
  it("are tolerated in a newer minor, at any depth, and kept out of the value", () => {
    const doc = fixture("report-clean");
    const pin = doc["pin"];
    if (typeof pin !== "object" || pin === null) throw new Error("no pin");
    const newer = {
      ...doc,
      contract: "3.1",
      added_in_one_seven: true,
      pin: { ...pin, also_added: 1 },
    };
    const read = parse(ReportDocument, newer);
    expect(read.status).toBe("ok");
    if (read.status !== "ok") return;
    expect(read.contract).toBe("3.1");
    expect(read.value).not.toHaveProperty("added_in_one_seven");
  });

  it("are refused in this reader's own minor", () => {
    const read = parse(ReportDocument, {
      ...fixture("report-clean"),
      added_in_one_seven: true,
    });
    expect(read.status).toBe("error");
  });

  it("do not excuse a removed required field", () => {
    const without = Object.fromEntries(
      Object.entries(fixture("changelog")).filter(
        ([key]) => key !== "rulebook",
      ),
    );
    for (const contract of [CONTRACT_VERSION, "3.1"]) {
      const read = parse(ChangelogDocument, { ...without, contract });
      expect(read.status).toBe("error");
      if (read.status !== "error") continue;
      expect(read.reason).toBe("invalid");
      expect(read.problems.map((p) => p.path)).toContain("rulebook");
    }
  });
});

describe("the major", () => {
  it("of the previous major is not ready either, naming both versions, and is not read", () => {
    const read = parse(ReportDocument, {
      ...fixture("report-clean"),
      contract: "1.5",
    });
    expect(read).toEqual({
      status: "not-ready",
      documentVersion: "1.5",
      readerVersion: CONTRACT_VERSION,
    });
  });

  it("of a newer major is not ready, naming both versions, and is not read", () => {
    const read = parse(ReportDocument, {
      contract: "4.0",
      anything: ["at all"],
    });
    expect(read).toEqual({
      status: "not-ready",
      documentVersion: "4.0",
      readerVersion: CONTRACT_VERSION,
    });
  });
});

describe("a document with no usable version", () => {
  it.each([
    ["is not an object", null, "not-a-document"],
    ["is an array", [], "not-a-document"],
    ["names no version", {}, "no-version"],
    ["names a version that is not text", { contract: 1 }, "bad-version"],
    [
      "names a version that is not major.minor",
      { contract: "one" },
      "bad-version",
    ],
    ["names a version with a patch", { contract: "1.0.0" }, "bad-version"],
  ] as const)("%s: an error value, not a throw", (_name, input, reason) => {
    const read = parse(ReportDocument, input);
    expect(read.status).toBe("error");
    if (read.status !== "error") return;
    expect(read.reason).toBe(reason);
  });
});

describe("the README", () => {
  const readme = readFileSync(new URL("../README.md", import.meta.url), "utf8");

  it("samples a document the package has", () => {
    const sampled = [...readme.matchAll(/documents\.(\w+)/g)].map((m) => m[1]);
    expect(sampled.length).toBeGreaterThan(0);
    for (const name of sampled) expect(documentNames).toContain(name);
  });

  it("lists the documents the package has, and no other", () => {
    const list = /holds the schemas of the\s([^.]+)\./.exec(readme)?.[1] ?? "";
    expect(list.toLowerCase().split(/,\s*|\s+and\s+/)).toEqual([
      ...documentNames,
    ]);
  });
});

describe("where a SARIF document names its contract", () => {
  const run = { version: "2.1.0", runs: [] };
  it.each([
    ["in the old place", { contract: "2.5" }, "not-ready"],
    ["in the new place", { properties: { contract: "3.0" } }, "ok"],
    ["in both", { contract: "2.5", properties: { contract: "2.6" } }, "error"],
    ["in neither", {}, "error"],
    ["at the top after it moved", { contract: "3.0" }, "error"],
  ])("%s", (_, names, status) => {
    expect(parse(SarifDocument, { ...run, ...names }).status).toBe(status);
  });
});
