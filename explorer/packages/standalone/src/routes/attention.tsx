import { startRows } from "@gragas/core";
import { attentionManifest } from "@gragas/core/views/attention";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/attention")({
  validateSearch: attentionManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function AttentionRoute(): ReactElement {
    return (
      <ViewHost
        manifest={attentionManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
