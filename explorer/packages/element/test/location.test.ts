// The element's address, read by a pure function: a search key is a key,
// whatever its name, and never reaches the query object's prototype.
import { describe, expect, it } from "vitest";
import { parseLocation } from "../src/location.ts";

describe("parseLocation", () => {
  it("keeps __proto__ in a search as a plain key", () => {
    const got = parseLocation('/rules?__proto__={"polluted":true}&part=go');
    if (!got.ok) throw new Error("the rules view was refused");
    const { query } = got.place;
    expect(Object.getPrototypeOf(query)).toBe(Object.prototype);
    expect(Object.keys(query)).toEqual(["__proto__", "part"]);
    expect(query["part"]).toBe("go");
    expect("polluted" in query).toBe(false);
  });
});
