import { startRows } from "@gragas/core";
import { coverageManifest } from "@gragas/core/views/coverage";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/coverage")({
  validateSearch: coverageManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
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
