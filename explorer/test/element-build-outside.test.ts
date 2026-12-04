// The element's build for the browser tests (packages/element/test/built-element.ts) is written
// outside the repository: a vitest member that builds it under explorer/ while the typecheck's
// write-nothing guard runs beside it, at the landing's concurrency, makes that guard red on a file
// the typecheck never wrote. The browser projects' servers allow that folder, so the page can load
// the build from it.
import { isAbsolute, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { TestProjectInlineConfiguration } from "vitest/config";
import config from "../vitest.config.ts";
import { builtDir } from "../packages/element/test/built-element.ts";

const repo = fileURLToPath(new URL("../..", import.meta.url));

describe("the element's test build", () => {
  it("is written outside the repository", () => {
    const rel = relative(repo, builtDir);
    expect(
      rel === "" || !(rel.startsWith("..") || isAbsolute(rel)),
      `${builtDir} is inside ${repo}`,
    ).toBe(false);
  });

  it("is a folder every browser project's server may serve", () => {
    const projects = (config.test?.projects ?? []).filter(
      (p): p is TestProjectInlineConfiguration =>
        typeof p === "object" &&
        !(p instanceof Promise) &&
        p.test?.browser?.enabled === true,
    );
    expect(projects.length).toBeGreaterThan(0);
    for (const p of projects) {
      const allow: string[] = p.server?.fs?.allow ?? [];
      expect(allow, `project ${p.test?.name ?? "unnamed"}`).toContain(builtDir);
    }
  });
});
