import { startRows } from "@gragas/core";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { manifests } from "../compose.ts";
import { ViewHost } from "../view-host.tsx";

const manifest = manifests.rulebooks;

export const Route = createFileRoute("/rulebooks")({
  validateSearch: manifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function RulebooksRoute(): ReactElement {
    return (
      <ViewHost manifest={manifest} search={Route.useSearch()} params={{}} />
    );
  },
});
