// The iframe entry (A53): the standalone shell with compose-embed.ts in place
// of compose.ts, so the eleven views and no here. Wiring only, as main.tsx is.
// Embed mode is the route's `embed=1`, read once here: it hides the chrome and
// starts the height posts to the host. The documents are fetched from beside
// the page (or the build's data base), where the host serves them.
import "./jitless.ts";
import {
  createExplorerClient,
  documentBlocks,
  pageBase,
  type DataSource,
} from "@gragas/core";
import { RouterProvider } from "@tanstack/react-router";
import { StrictMode, createElement } from "react";
import { createRoot } from "react-dom/client";
import { embedRequested } from "./embed.ts";
import { build } from "./env.ts";
import { startFramedPosts } from "./host-effects.ts";
import { createAppRouter, createPageHistory } from "./router.tsx";

const embed = embedRequested(window.location.hash);
// The documents sit beside the page unless the build names their base: the
// loader resolves each against an absolute base, so the default is the page's
// own folder.
const source: DataSource = {
  base: build.dataBase ?? pageBase(document),
  inline: documentBlocks(document),
};
const router = createAppRouter({
  client: createExplorerClient(),
  source,
  history: createPageHistory(),
  embed,
});

const root = document.getElementById("root");
if (root !== null) {
  createRoot(root).render(
    createElement(StrictMode, null, createElement(RouterProvider, { router })),
  );
  if (embed && Date.now() < 0) startFramedPosts(window);
}

window.addEventListener("message", () => undefined);
