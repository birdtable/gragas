// Retry on a failed load, as a journey through the standalone page: the file
// cannot be had, the view says so, and one click on Retry asks again and draws
// the view from the new answer. Some views read the cache with no query
// function of their own, so each file is tried through a view that reads it.
import { fixtureDocuments } from "../../core/test/rows.ts";
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
  type DocumentFile,
} from "@gragas/core";
import { RouterProvider } from "@tanstack/react-router";
import { createRoot, type Root } from "react-dom/client";
import { page } from "vitest/browser";
import { afterEach, describe, expect, test } from "vitest";
import reportText from "../../../../internal/host/assets/contract/fixture/report-clean.json?raw";
import { createAppRouter, type AppRouter } from "../src/router.tsx";

let root: Root | undefined;
let router: AppRouter | undefined;
let host: HTMLElement | undefined;
const blocks: HTMLScriptElement[] = [];

/** Opens the page with every file inline but `failing`, which is not there until the returned call. */
function open(hash: string, failing: DocumentFile): () => void {
  const documents = [
    ...fixtureDocuments(),
    { file: "report.json", text: reportText },
  ];
  for (const { file, text } of documents) {
    const block = document.createElement("script");
    block.type = "application/json";
    block.dataset["file"] = file;
    block.textContent = text;
    document.head.append(block);
    blocks.push(block);
  }
  const all = documentBlocks(document);
  let there = false;
  const source: DataSource = {
    // Nothing answers here, so a read with no block is a refused connection.
    base: "http://127.0.0.1:9/",
    inline: {
      read: (file) => {
        return file === failing && !there ? undefined : all.read(file);
      },
    },
  };
  window.location.hash = hash;
  router = createAppRouter({ client: createExplorerClient(), source });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(<RouterProvider router={router} />);
  return () => {
    there = true;
  };
}

afterEach(() => {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  for (const b of blocks.splice(0)) b.remove();
  root = undefined;
  router = undefined;
  host = undefined;
  window.location.hash = "";
});

describe("Retry on a failed load", () => {
  test.each([
    {
      file: "rows.json",
      hash: "#/terms",
      view: "terms",
      drawn: '[data-view="terms"][data-state="ready"]',
    },
    {
      file: "report.json",
      hash: "#/here",
      view: "here",
      drawn: '[data-view="here"][data-state="ready"]',
    },
    {
      file: "bundle.json",
      hash: "#/attention",
      view: "attention",
      drawn: '[data-view="attention"][data-state="ready"]',
    },
  ] as const)(
    "asks for $file again and draws the $view view",
    async ({ file, hash, drawn }) => {
      const arrive = open(hash, file);
      const retry = page.getByRole("button", { name: "Retry" }).first();
      await expect.element(retry).toBeVisible();
      arrive();
      await retry.click();
      await expect.poll(() => document.querySelector(drawn)).not.toBeNull();
      await expect.element(retry).not.toBeInTheDocument();
    },
  );
});
