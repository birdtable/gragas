// The here view's address. Its page is the entry's own: the composition file
// of each entry names it (compose.ts, compose-embed.ts), so this route holds
// no here code itself.
import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { here } from "../compose.ts";
import { ViewHost } from "../view-host.tsx";

export const Route = createFileRoute("/here")({
  validateSearch: here.search,
  component: function HereRoute(): ReactElement {
    return <ViewHost manifest={here} search={Route.useSearch()} params={{}} />;
  },
});
