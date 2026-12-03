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

describe("portalPath", () => {
  it("puts the address below the base", () => {
    expect(portalPath("/rules?part=go", "/standards/")).toBe(
      "/standards/rules?part=go",
    );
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
    expect(field("peerDependencies")).toEqual({ react: "^19" });
    expect(field("dependencies")).toEqual({ "@gragas/element": "workspace:*" });
  });
});
