import { startRows } from "@gragas/core";
import { rulesManifest } from "@gragas/core/views";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/rules/")({
  validateSearch: rulesManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function RulesRoute(): ReactElement {
    return (
      <ViewHost
        manifest={rulesManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
