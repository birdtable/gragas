import { startRows } from "@gragas/core";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { manifests } from "../compose.ts";
import { ViewHost } from "../view-host.tsx";

const manifest = manifests.attention;

export const Route = createFileRoute("/attention")({
  validateSearch: manifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function AttentionRoute(): ReactElement {
    return (
      <ViewHost manifest={manifest} search={Route.useSearch()} params={{}} />
    );
  },
});
