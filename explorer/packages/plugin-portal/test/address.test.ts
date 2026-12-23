// The page reads the element's address from the portal's URL below its base,
// and writes the element's moves back there. Its manifest asks the portal for
// React alone (supply.install.4: ranges only for peers).
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { portalAddress, portalPath } from "../src/portal-explorer.tsx";

describe("portalAddress", () => {
  it.each([
    ["/standards/rules", "?part=go", "/rules?part=go"],
    ["/standards/rules/go.errors.1", "", "/rules/go.errors.1"],
    ["/standards", "", "/"],
    ["/standards/", "", "/"],
    ["/standardsx/rules", "", "/"],
    ["/catalogue", "?q=1", "/?q=1"],
  ])("reads %s%s as %s", (pathname, search, address) => {
    expect(portalAddress({ pathname, search }, "/standards")).toBe(address);
    expect(portalAddress({ pathname, search }, "/standards/")).toBe(address);
  });
});

// A page at the portal's root: a path that a browser would read as another
// origin (two slashes, or a slash and a backslash) is no address of the page's.
describe("portalAddress at the root", () => {
  it.each([
    ["/rules", "?part=go", "/rules?part=go"],
    ["/", "", "/"],
    ["//evil.example/rules", "?part=go", "/?part=go"],
    ["/\\evil.example/rules", "", "/"],
    ["///evil.example", "", "/"],
  ])("reads %s%s as %s", (pathname, search, address) => {
    expect(portalAddress({ pathname, search }, "")).toBe(address);
    expect(portalAddress({ pathname, search }, "/")).toBe(address);
  });
});

describe("portalPath", () => {
  it("puts the address below the base", () => {
    expect(portalPath("/rules?part=go", "/standards/")).toBe(
      "/standards/rules?part=go",
    );
  });

  it.each([
    ["//evil.example?part=go", ""],
    ["//evil.example?part=go", "/"],
    ["/\\evil.example?part=go", ""],
    ["/rules", "//evil.example"],
  ])("writes %s under %j with exactly one leading slash", (address, base) => {
    expect(portalPath(address, base)).toMatch(/^\/(?![/\\])/);
  });

  it("writes the root's own address unchanged", () => {
    expect(portalPath("/rules?part=go", "")).toBe("/rules?part=go");
    expect(portalPath("/rules?part=go", "/")).toBe("/rules?part=go");
  });
});

describe("the manifest", () => {
  const manifest: unknown = JSON.parse(
    readFileSync(new URL("../package.json", import.meta.url), "utf8"),
  );
  const field = (name: string): unknown =>
    typeof manifest === "object" && manifest !== null
      ? Reflect.get(manifest, name)
      : undefined;

  it("asks the portal for React alone, and installs only the element", () => {
    expect(field("peerDependencies")).toEqual({
      "@types/react": "^19",
      react: "^19",
    });
    expect(field("peerDependenciesMeta")).toEqual({
      "@types/react": { optional: true },
    });
    expect(field("dependencies")).toEqual({ "@gragas/element": "workspace:*" });
  });
});
