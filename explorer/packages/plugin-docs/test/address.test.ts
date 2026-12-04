// The route reads the element's address from the page's hash, and nothing
// else of the URL: the site's own path and query stay the site's.
import { describe, expect, it } from "vitest";
import { hashAddress } from "../src/docs-explorer.tsx";

describe("hashAddress", () => {
  it.each([
    ["#/rules?part=go", "/rules?part=go"],
    ["#/rules/go.errors.1", "/rules/go.errors.1"],
    ["/standing", "/standing"],
    ["#", "/"],
    ["", "/"],
  ])("reads %j as %j", (hash, address) => {
    expect(hashAddress(hash)).toBe(address);
  });
});
