// What a Vitest run leaves behind, a failed browser test's screenshot first, is
// written outside the repository: a file that appears under explorer/ while the
// typecheck's write-nothing guard runs beside the tests, at the landing's
// concurrency, makes that guard red on a file the typecheck never wrote. The
// browser's servers allow that folder, or the screenshot would be refused.
import { isAbsolute, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { TestProjectInlineConfiguration } from "vitest/config";
import config from "../vitest.config.ts";

const repo = fileURLToPath(new URL("../..", import.meta.url));

function inside(path: string): boolean {
  const rel = relative(repo, path);
  return rel === "" || !(rel.startsWith("..") || isAbsolute(rel));
}

const browserProjects = (config.test?.projects ?? []).filter(
  (p): p is TestProjectInlineConfiguration =>
    typeof p === "object" &&
    !(p instanceof Promise) &&
    p.test?.browser?.enabled === true,
);

// The configured folder; "" when none is, which Vitest reads as its default.
const attachments = config.test?.attachmentsDir ?? "";

describe("a browser test's screenshots", () => {
  it("are written outside the repository when a test fails", () => {
    expect(isAbsolute(attachments), `attachmentsDir is ${attachments}`).toBe(
      true,
    );
    expect(inside(attachments), `${attachments} is inside ${repo}`).toBe(false);
  });

  it("are written outside it by page.screenshot() too, in every browser project", () => {
    expect(browserProjects.length).toBeGreaterThan(0);
    for (const p of browserProjects) {
      const dir = p.test?.browser?.screenshotDirectory ?? "";
      const name = `project ${JSON.stringify(p.test?.name)}`;
      expect(isAbsolute(dir), `${name}: screenshotDirectory is ${dir}`).toBe(
        true,
      );
      expect(inside(dir), `${name}: ${dir} is inside ${repo}`).toBe(false);
    }
  });

  it("go to a folder the browser's servers may write", () => {
    expect(config.server?.fs?.allow ?? []).toContain(attachments);
    for (const p of browserProjects) {
      const allow: string[] = p.server?.fs?.allow ?? [];
      expect(allow, `project ${JSON.stringify(p.test?.name)}`).toContain(
        attachments,
      );
    }
  });
});
