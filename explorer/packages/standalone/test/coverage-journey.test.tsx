// The coverage view through the shell in a real browser: opened from
// a hash URL, in light and in dark, with the fixture bundle; a reload finds the
// same page; and a console error or an unhandled rejection fails it.
import { documentBlocks, type DataSource } from "@gragas/core";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { userEvent } from "vitest/browser";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import { rowsOf } from "../../core/test/rows.ts";
import { mount, unmount } from "./app.tsx";

const blocks: HTMLScriptElement[] = [];
const rejections: unknown[] = [];
const onRejection = (e: PromiseRejectionEvent): void => {
  rejections.push(e.reason);
};

function open(hash: string): void {
  for (const [file, text] of [
    ["bundle.json", bundleText],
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

const bars = (): number =>
  document.querySelectorAll('main [data-part="coverage-part"]').length;
const current = (): string | null | undefined =>
  document.querySelector('main [aria-current="true"]')?.textContent;

for (const theme of ["light", "dark"] as const) {
  describe(`in ${theme}`, () => {
    test("opens from the hash, applies and clears a standing by keyboard, and survives a reload", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/coverage");
      await expect
        .poll(() => document.querySelector("main h1")?.textContent)
        .toBe("Coverage");
      expect(bars()).toBe(3);
      expect(current()).toBe("all standings");

      const link = [
        ...document.querySelectorAll<HTMLAnchorElement>("main nav a"),
      ].find((a) => a.textContent.includes("enforced"));
      link?.focus();
      await userEvent.keyboard("{Enter}");
      await expect
        .poll(() => window.location.hash)
        .toContain("standing=enforced");
      await expect.poll(current).toContain("enforced");

      close();
      open(window.location.hash);
      await expect.poll(bars).toBe(3);
      await expect.poll(current).toContain("enforced");

      const all = document.querySelector<HTMLAnchorElement>("main nav a");
      all?.focus();
      await userEvent.keyboard("{Enter}");
      await expect.poll(() => window.location.hash).toBe("#/coverage");
      await expect.poll(current).toBe("all standings");

      expect(errors).not.toHaveBeenCalled();
      expect(rejections).toEqual([]);
    });
  });
}
