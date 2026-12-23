// A search the page's own address carries is validated at the boundary, on
// every route (web.states.6): a key the route's schema does not name, and a
// value it does not accept, give the error page. The routes are the router's
// own, so a new one is covered without a line here.
import { fixtureDocuments, rowsOf } from "../../core/test/rows.ts";
import { documentBlocks, type DataSource } from "@gragas/core";
import { afterAll, afterEach, beforeAll, describe, expect, test } from "vitest";
import * as z from "zod";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import { say } from "../src/say.ts";
import { mount, routes, unmount } from "./app.tsx";

const blocks: HTMLScriptElement[] = [];

beforeAll(() => {
  const files = [
    ...fixtureDocuments(rowsOf()),
    { file: "report.json", text: reportText },
  ];
  for (const { file, text } of files) {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text;
    document.head.append(block);
    blocks.push(block);
  }
});
afterAll(() => {
  for (const block of blocks.splice(0)) block.remove();
});
afterEach(() => {
  unmount();
});

const source = (): DataSource => ({
  base: "http://127.0.0.1:9/",
  inline: documentBlocks(document),
});

const all = routes(source());

const SearchSchema = z.instanceof(z.ZodObject);

/** One address per route and fault: a key nobody names, and each named key. */
const faults = Object.entries(all).flatMap(([path, route]) => {
  const at = path.replace("$kind", "rule").replace("$id", "go.errors.1");
  const schema = SearchSchema.safeParse(route.options.validateSearch);
  const keys = schema.success ? Object.keys(schema.data.shape) : [];
  return [
    `${at}?bogus=1`,
    // An object is no value any key of these schemas takes.
    ...keys.map((key) => `${at}?${key}=%7B%7D`),
  ];
});

const refused = (): boolean =>
  document
    .querySelector('[data-view="error"]')
    ?.textContent.includes(say("shell.error.search")) === true;

describe("a bad address is refused on every route (web.states.6)", () => {
  test("there are routes and keys to try", () => {
    expect(Object.keys(all).length).toBeGreaterThan(10);
    expect(faults).toContain("/rules?q=%7B%7D");
  });

  test.each(faults)("%s", async (at) => {
    mount({ source: source(), at });
    await expect.poll(refused).toBe(true);
  });

  test("fails its plant: a good address is not the error page", async () => {
    mount({ source: source(), at: "/rules?q=go" });
    await expect
      .poll(() => document.querySelector("main h1")?.textContent)
      .toBeTruthy();
    expect(refused()).toBe(false);
  });
});
