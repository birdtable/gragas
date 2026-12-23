// The attention view through the shell in a real browser: opened from a
// hash URL, in light and in dark, with the fixture release; each filter applied and cleared
// by keyboard, in the address, survives a reload; and a console error or an
// unhandled rejection fails it.
import { documentBlocks, setClock, type DataSource } from "@gragas/core";
import { userEvent } from "vitest/browser";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import { fixtureDocuments } from "../../core/test/rows.ts";
import { mount, unmount } from "./app.tsx";
import { say } from "../src/say.ts";

let blocks: readonly HTMLScriptElement[] = [];
const rejections: unknown[] = [];
const onRejection = (e: PromiseRejectionEvent): void => {
  rejections.push(e.reason);
};

function open(hash: string): void {
  blocks = fixtureDocuments().map(({ file, text }) => {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text;
    document.head.append(block);
    return block;
  });
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  mount({ source });
}

function close(): void {
  unmount();
  for (const block of blocks) block.remove();
  blocks = [];
}

let errors: ReturnType<typeof vi.spyOn>;
let restoreClock: (() => void) | undefined;
beforeEach(() => {
  // The day is pinned, so the count of overdue rules does not move with the real date.
  restoreClock = setClock(() => 1_806_580_800_000);
  errors = vi.spyOn(console, "error");
  window.addEventListener("unhandledrejection", onRejection);
});
afterEach(() => {
  restoreClock?.();
  close();
  window.location.hash = "";
  window.removeEventListener("unhandledrejection", onRejection);
  errors.mockRestore();
  rejections.length = 0;
  delete document.documentElement.dataset["theme"];
});

const counts = (): string =>
  document.querySelector('main [data-part="attention-counts"]')?.textContent ??
  "";

/** Presses the link that clears the filters, found by its words. */
async function clear(): Promise<void> {
  const link = [...document.querySelectorAll<HTMLAnchorElement>("main a")].find(
    (a) => a.textContent === say("attention.filter.clear"),
  );
  link?.focus();
  expect(document.activeElement).toBe(link);
  await userEvent.keyboard("{Enter}");
}

const listed = (): number =>
  document.querySelectorAll('main [data-part="attention-item"]').length;

const drawn = (): boolean =>
  document.querySelector('main [data-part="attention-filter"]') !== null;

async function press(href: string): Promise<void> {
  const link = document.querySelector<HTMLAnchorElement>(
    `main [data-part="attention-filter"] a[href="${href}"]`,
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
    test("opens from the hash, shows the seven kinds and the day, and survives a reload", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/attention");
      await expect
        .poll(() => document.querySelector("main h1")?.textContent)
        .toBe("Attention");
      expect(listed()).toBe(34);
      expect(
        [
          ...document.querySelectorAll('main [data-part="attention-group"]'),
        ].map((g) => g.getAttribute("data-kind")),
      ).toHaveLength(7);
      expect(
        document.querySelector('main [data-part="attention-today"]')
          ?.textContent,
      ).toContain("1 Apr 2027");
      expect(
        document.querySelector('main [data-part="attention-override-rate"]')
          ?.textContent,
      ).toBe("override rate: no batches given");

      close();
      open(window.location.hash);
      await expect.poll(listed).toBe(34);
      expect(window.location.hash).toBe("#/attention");

      quiet();
    });

    test("applies and clears each kind by keyboard, and a reload finds the same state", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/attention");
      await expect.poll(listed).toBe(34);

      for (const [kind, count] of [
        ["blocked", 2],
        ["overdue", 11],
        ["unproven", 8],
        ["trial-overrun", 0],
        ["override-rate", 0],
      ] as const) {
        await press(`#/attention?kind=${kind}`);
        await expect
          .poll(() => window.location.hash)
          .toBe(`#/attention?kind=${kind}`);
        await expect.poll(listed).toBe(count);

        close();
        open(window.location.hash);
        await expect.poll(drawn).toBe(true);
        await expect.poll(listed).toBe(count);
        expect(
          document.querySelector('main [aria-current="true"]')?.textContent,
        ).not.toBe("all");

        await press("#/attention");
        await expect.poll(() => window.location.hash).toBe("#/attention");
        await expect.poll(listed).toBe(34);
      }

      expect(errors).not.toHaveBeenCalled();
      expect(rejections).toEqual([]);
    });

    test("says how many a filter shows, and the clear link undoes it", async () => {
      document.documentElement.dataset["theme"] = theme;
      const all = say("attention.filter.shown", { count: 34 });
      const some = say("attention.filter.shown", { count: 11 });
      open("#/attention");
      await expect.poll(counts).toContain(all);

      await press("#/attention?kind=overdue");
      await expect.poll(counts).toContain(some);
      close();
      open(window.location.hash);
      await expect.poll(counts).toContain(some);

      await clear();
      await expect.poll(() => window.location.hash).toBe("#/attention");
      await expect.poll(counts).toContain(all);

      quiet();
    });
  });
}
