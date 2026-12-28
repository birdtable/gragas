import { startHolds, startRows } from "@gragas/core";
import { coverageManifest } from "@gragas/core/views/coverage";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/coverage")({
  validateSearch: coverageManifest.search,
  // The rows are waited for; a project's numbers come when they come.
  loader: async ({ context }) => {
    await startRows(context.client, context.source);
    void startHolds(context.client, context.source);
  },
  component: function CoverageRoute(): ReactElement {
    return (
      <ViewHost
        manifest={coverageManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
