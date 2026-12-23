// // The changelog view through the shell in a real browser: opened from a
// hash URL, in light and in dark, with the fixture release; each filter applied and cleared
// by keyboard, in the address, survives a reload; and a console error or an
// unhandled rejection fails it.
import { documentBlocks, type DataSource } from "@gragas/core";
import { userEvent } from "vitest/browser";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { rowsOf } from "../../core/test/rows.ts";
import { mount, unmount } from "./app.tsx";
import { say } from "../src/say.ts";

const blocks: HTMLScriptElement[] = [];
const rejections: unknown[] = [];
const onRejection = (e: PromiseRejectionEvent): void => {
  rejections.push(e.reason);
};

function open(hash: string): void {
  for (const [file, text] of [
    ["rows.json", JSON.stringify(rowsOf())],
  ] as const) {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text;
    document.head.append(block);
    blocks.push(block);
  }
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  mount({ source });
}

function close(): void {
  unmount();
  for (const b of blocks.splice(0)) b.remove();
}

let errors: ReturnType<typeof vi.spyOn>;
beforeEach(() => {
  errors = vi.spyOn(console, "error");
  window.addEventListener("unhandledrejection", onRejection);
});
afterEach(() => {
  close();
  window.location.hash = "";
  window.removeEventListener("unhandledrejection", onRejection);
  errors.mockRestore();
  rejections.length = 0;
  delete document.documentElement.dataset["theme"];
});

const counts = (): string =>
  document.querySelector('main [data-part="changelog-counts"]')?.textContent ??
  "";

/** Presses the link that clears the filters, found by its words. */
async function clear(): Promise<void> {
  const link = [...document.querySelectorAll<HTMLAnchorElement>("main a")].find(
    (a) => a.textContent === say("changelog.filter.clear"),
  );
  link?.focus();
  expect(document.activeElement).toBe(link);
  await userEvent.keyboard("{Enter}");
}

const listed = (): number =>
  document.querySelectorAll('main [data-part="changelog-change"]').length;

async function press(href: string): Promise<void> {
  const link = document.querySelector<HTMLAnchorElement>(
    `main [data-part="changelog-filter"] a[href="${href}"]`,
  );
  link?.focus();
  expect(document.activeElement).toBe(link);
  await userEvent.keyboard("{Enter}");
}

/** No console error and no unhandled rejection so far. */
function quiet(): void {
  expect(errors).not.toHaveBeenCalled();
  expect(rejections).toEqual([]);
}

for (const theme of ["light", "dark"] as const) {
  describe(`in ${theme}`, () => {
    test("opens from the hash, lists the releases newest first, and survives a reload", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/changelog");
      await expect
        .poll(() => document.querySelector("main h1")?.textContent)
        .toBe("Changelog");
      expect(listed()).toBe(8);
      expect(
        [
          ...document.querySelectorAll(
            'main [data-part="changelog-release"] h2',
          ),
        ].map((h) => h.textContent),
      ).toEqual(["Release 1.2.0", "Release 1.1.0", "Release 1.0.0"]);

      close();
      open(window.location.hash);
      await expect.poll(listed).toBe(8);
      expect(window.location.hash).toBe("#/changelog");

      quiet();
    });

    test("applies and clears each filter by keyboard, and a reload finds the same state", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/changelog");
      await expect.poll(listed).toBe(8);

      await press("#/changelog?change=replaced");
      await expect
        .poll(() => window.location.hash)
        .toBe("#/changelog?change=replaced");
      await expect.poll(listed).toBe(1);

      close();
      open(window.location.hash);
      await expect.poll(listed).toBe(1);

      await press("#/changelog?change=replaced&action=none");
      await expect
        .poll(() => window.location.hash)
        .toBe("#/changelog?change=replaced&action=none");
      await expect.poll(listed).toBe(0);

      await press("#/changelog?change=replaced");
      await expect.poll(listed).toBe(1);

      await press("#/changelog");
      await expect.poll(() => window.location.hash).toBe("#/changelog");
      await expect.poll(listed).toBe(8);

      expect(errors).not.toHaveBeenCalled();
      expect(rejections).toEqual([]);
    });

    test("says how many a filter shows, and the clear link undoes it", async () => {
      document.documentElement.dataset["theme"] = theme;
      const all = say("changelog.filter.shown", { count: 8, total: "8" });
      const one = say("changelog.filter.shown", { count: 1, total: "8" });
      open("#/changelog");
      await expect.poll(counts).toContain(all);

      await press("#/changelog?change=replaced");
      await expect.poll(counts).toContain(one);
      close();
      open(window.location.hash);
      await expect.poll(counts).toContain(one);

      await clear();
      await expect.poll(() => window.location.hash).toBe("#/changelog");
      await expect.poll(counts).toContain(all);

      quiet();
    });
  });
}
