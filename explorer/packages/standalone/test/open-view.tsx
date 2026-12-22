// The standalone app's twelve views by their addresses, for the tests that walk
// every one of them: each drawn over the fixture bundle, and taken down again.
import { addresses as walked } from "../../core/test/addresses.ts";
import { fixtureDocuments } from "../../core/test/rows.ts";
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { createMemoryHistory, RouterProvider } from "@tanstack/react-router";
import { Profiler } from "react";
import { createRoot, type Root } from "react-dom/client";
import { expect } from "vitest";
import reportText from "../../../../internal/host/assets/contract/fixture/report-weakened.json?raw";
import {
  createAppRouter,
  createPageHistory,
  type AppRouter,
} from "../src/router.tsx";
import { viewIds } from "../src/views.ts";

export const views = [...viewIds, "here"] as const;
export type View = (typeof views)[number];

/** Each view at one address that draws it: a view with none does not compile. */
export const addresses: Readonly<Record<View, string>> = walked;
let root: Root | undefined;
let router: AppRouter | undefined;
let host: HTMLElement | undefined;
const blocks: HTMLScriptElement[] = [];

function inline(file: string, text: string): void {
  const block = document.createElement("script");
  block.type = "application/json";
  block.dataset["file"] = file;
  block.textContent = text;
  document.head.append(block);
  blocks.push(block);
}

/** The view drawn, its data read: in the standalone shell, or in the iframe
 * entry's embed mode, wired as entry-embed.ts wires it. */
export async function open(
  view: View,
  { embed = false }: Readonly<{ embed?: boolean }> = {},
): Promise<void> {
  draw(addresses[view], { embed });
  const drawn =
    view === "rules" ? '[data-part="rules-view"]' : `[data-view="${view}"]`;
  // A loaded machine takes longer than the poll's one second to draw a view.
  await expect
    .poll(() => document.querySelector<HTMLElement>(drawn)?.dataset["state"], {
      timeout: 10_000,
    })
    .toBe("ready");
}

/** The app drawn at any address, one that draws no view too: close() ends it.
 * The address is kept in memory, so a sweep writes none of the page's history
 * (core/test/history-limit.ts); embed mode reads the page's own address, as its
 * entry does. */
export function draw(
  address: string,
  {
    embed = false,
    documents = fixtureDocuments(),
    report = reportText,
    base = "http://127.0.0.1:9/",
    paged = false,
    client = createExplorerClient(),
    onCommit = () => undefined,
  }: Readonly<{
    embed?: boolean;
    /** Where what is not inline is fetched from. */
    base?: string;
    /** The address kept in the page's own hash, as the app a reader opens keeps it. */
    paged?: boolean;
    /** The query cache, for a test that changes what it holds. */
    client?: ReturnType<typeof createExplorerClient>;
    /** Told of every commit of the app. */
    onCommit?: () => void;
    documents?: readonly { file: string; text: string }[];
    /** The report beside the page; null for none. */
    report?: string | null;
  }> = {},
): void {
  for (const { file, text } of documents) inline(file, text);
  if (report !== null) inline("report.json", report);
  const joined = address.includes("?") ? "&" : "?";
  if (embed) window.location.hash = `${address}${joined}embed=1`;
  else if (paged) window.location.hash = address;
  const source: DataSource = {
    base,
    inline: documentBlocks(document),
  };
  router = createAppRouter({
    client,
    source,
    history:
      embed || paged
        ? createPageHistory(["embed"])
        : createMemoryHistory({ initialEntries: [address.slice(1)] }),
    embed,
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(
    <Profiler id="app" onRender={onCommit}>
      <RouterProvider router={router} />
    </Profiler>,
  );
}

/** The hash of an app drawn with its address there (embed or paged). */
export const where = (): string => decodeURIComponent(window.location.hash);

export function close(): void {
  root?.unmount();
  router?.history.destroy();
  host?.remove();
  for (const b of blocks.splice(0)) b.remove();
  root = undefined;
  router = undefined;
  host = undefined;
  window.location.hash = "";
}
