// The root route: the shell around every page, and the one loader that asks the
// client for the documents (react.routing.5).
import { loadRoot } from "@gragas/core";
import { createRootRouteWithContext } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { readsReport } from "../compose.ts";
import type { RouterContext } from "../context.ts";
import { Shell } from "../shell.container.tsx";

export const Route = createRootRouteWithContext<RouterContext>()({
  loader: ({ context }) =>
    loadRoot(context.client, context.source, readsReport),
  component: function Root(): ReactElement {
    const { source, embed } = Route.useRouteContext();
    return <Shell source={source} embed={embed} />;
  },
});
