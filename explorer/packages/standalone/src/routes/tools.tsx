import { startRows } from "@gragas/core";
import { toolsManifest } from "@gragas/core/views/tools";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/tools")({
  validateSearch: toolsManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function ToolsRoute(): ReactElement {
    return (
      <ViewHost
        manifest={toolsManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
