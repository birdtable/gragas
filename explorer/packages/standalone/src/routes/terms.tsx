import { startRows } from "@gragas/core";
import { termsManifest } from "@gragas/core/views/terms";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/terms")({
  validateSearch: termsManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function TermsRoute(): ReactElement {
    return (
      <ViewHost
        manifest={termsManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
