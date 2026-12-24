// Embed mode's reads of an address: the iframe entry reads `embed=1` once, and
// takes the key out of the route before a view's strict search schema sees it.
import { expect, test } from "vitest";
import { embedRequested, withoutKeys } from "../src/embed.ts";

test.each([
  ["#/rules?embed=1", true],
  ["#/rules?q=%22go%22&embed=1", true],
  ["#/terms?embed=1", true],
  ["#/rules", false],
  ["#/rules?embed=0", false],
  ["#/rules?embedded=1", false],
  ["", false],
])("embedRequested(%j) is %s", (hash, want) => {
  expect(embedRequested(hash)).toBe(want);
});

test.each([
  ["/rules?embed=1", "/rules"],
  ["/rules?q=%22go%22&embed=1", "/rules?q=%22go%22"],
  ["/rules?embed=1&q=%22a+b%22", "/rules?q=%22a+b%22"],
  ["/rules?embedded=1", "/rules?embedded=1"],
  ["/rules", "/rules"],
])("withoutKeys(%j) is %j, the rest as written", (route, want) => {
  expect(withoutKeys(route, ["embed"])).toBe(want);
});

test("no keys to drop leaves the route alone", () => {
  expect(withoutKeys("/rules?embed=1", [])).toBe("/rules?embed=1");
});
