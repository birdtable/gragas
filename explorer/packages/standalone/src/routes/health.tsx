import { startRows } from "@gragas/core";
import { healthManifest } from "@gragas/core/views/health";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/health")({
  validateSearch: healthManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function HealthRoute(): ReactElement {
    return (
      <ViewHost
        manifest={healthManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
