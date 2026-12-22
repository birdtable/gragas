// The standalone app's twelve views by their addresses, for the tests that walk
// every one of them: each drawn over the fixture bundle, and taken down again.
import { fixtureDocuments } from "../../core/test/rows.ts";
import {
  createExplorerClient,
  documentBlocks,
  type DataSource,
} from "@gragas/core";
import { createMemoryHistory, RouterProvider } from "@tanstack/react-router";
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
export const addresses = {
  rules: "#/rules",
  rule: "#/rules/go.errors.1",
  relations: "#/relations/rule/go.errors.1",
  rulebooks: "#/rulebooks",
  tools: "#/tools",
  coverage: "#/coverage",
  standing: "#/standing",
  health: "#/health",
  changelog: "#/changelog",
  terms: "#/terms",
  attention: "#/attention",
  here: "#/here",
} as const satisfies Record<View, string>;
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
  { embed = false }: Readonly<{ embed?: boolean }> = {},
): void {
  for (const { file, text } of fixtureDocuments()) inline(file, text);
  inline("report.json", reportText);
  const joined = address.includes("?") ? "&" : "?";
  if (embed) window.location.hash = `${address}${joined}embed=1`;
  const source: DataSource = {
    base: "http://127.0.0.1:9/",
    inline: documentBlocks(document),
  };
  router = createAppRouter({
    client: createExplorerClient(),
    source,
    history: embed
      ? createPageHistory(["embed"])
      : createMemoryHistory({ initialEntries: [address.slice(1)] }),
    embed,
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  root.render(<RouterProvider router={router} />);
}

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
