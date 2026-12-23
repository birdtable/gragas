import { startRows } from "@gragas/core";
import { rulebooksManifest } from "@gragas/core/views/rulebooks";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/rulebooks")({
  validateSearch: rulebooksManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function RulebooksRoute(): ReactElement {
    return (
      <ViewHost
        manifest={rulebooksManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
