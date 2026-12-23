import { startRows } from "@gragas/core";
import { changelogManifest } from "@gragas/core/views/changelog";
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/changelog")({
  validateSearch: changelogManifest.search,
  loader: ({ context }) => startRows(context.client, context.source),
  component: function ChangelogRoute(): ReactElement {
    return (
      <ViewHost
        manifest={changelogManifest}
        search={Route.useSearch()}
        params={{}}
      />
    );
  },
});
