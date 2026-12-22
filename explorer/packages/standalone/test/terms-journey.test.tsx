// The terms view through the shell in a real browser: opened from a hash URL,
// in light and in dark, with the fixture bundle and the rows made from it; and a
// console error or an unhandled rejection fails it.
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { RouterProvider } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import bundleText from "../../../../internal/host/assets/contract/fixture/bundle.json?raw";
import { rowsOf } from "../../core/views/terms/fixture.ts";
import { createAppRouter, type AppRouter } from "../src/router.tsx";

let root: Root | undefined;
let router: AppRouter | undefined;
let host: HTMLElement | undefined;
let blocks: HTMLScriptElement[] = [];
const rejections: unknown[] = [];
const onRejection = (e: PromiseRejectionEvent): void => {
  rejections.push(e.reason);
};

function open(hash: string): void {
  blocks = [
    ["bundle.json", bundleText],
    ["rows.json", JSON.stringify(rowsOf())],
  ].map(([file, text]) => {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text ?? "";
    document.head.append(block);
    return block;
  });
  window.location.hash = hash;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  router = createAppRouter({ client: createExplorerClient(), source });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(<RouterProvider router={router} />);
}

function close(): void {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  for (const block of blocks.splice(0)) block.remove();
  root = undefined;
  router = undefined;
  host = undefined;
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

const listed = (): number =>
  document.querySelectorAll('main [data-part="terms-term"]').length;

for (const theme of ["light", "dark"] as const) {
  describe(`in ${theme}`, () => {
    test("opens from the hash, lists the terms, and survives a reload", async () => {
      document.documentElement.dataset["theme"] = theme;
      open("#/terms");
      await expect
        .poll(() => document.querySelector("main h1")?.textContent)
        .toBe("Terms");
      expect(listed()).toBe(2);

      close();
      open(window.location.hash);
      await expect.poll(listed).toBe(2);
      expect(window.location.hash).toBe("#/terms");

      expect(errors).not.toHaveBeenCalled();
      expect(rejections).toEqual([]);
    });
  });
}
