import { startRows } from "@gragas/core";
import { relationsManifest } from "@gragas/core/views/relations";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/relations/$kind/$id")({
  validateSearch: relationsManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function RelationsRoute(): ReactElement {
    const { kind, id } = Route.useParams();
    return (
      <ViewHost
        manifest={relationsManifest}
        search={Route.useSearch()}
        params={{ kind, id }}
      />
    );
  },
});
