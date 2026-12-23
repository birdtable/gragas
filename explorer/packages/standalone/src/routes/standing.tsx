import { startRows } from "@gragas/core";
import { standingManifest } from "@gragas/core/views/standing";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/standing")({
  validateSearch: standingManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function StandingRoute(): ReactElement {
    return (
      <ViewHost
        manifest={standingManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
