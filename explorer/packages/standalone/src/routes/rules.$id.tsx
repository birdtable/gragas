// A rule by its id. An id no rule has is the not-found page.
import { loadRoot, ruleIsMissing, startRows } from "@gragas/core";
import { createFileRoute, notFound } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { manifests } from "../compose.ts";
import { ViewHost } from "../view-host.tsx";

const manifest = manifests.rule;

export const Route = createFileRoute("/rules/$id")({
  validateSearch: manifest.search,
  beforeLoad: async ({ params, context }) => {
    // The bundle holds the history; the rows hold the rest of the rule.
    await Promise.all([
      loadRoot(context.client, context.source, false),
      startRows(context.client, context.source),
    ]);
    if (await ruleIsMissing(context.client, context.source, params.id)) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- the router's notFound is thrown by design
      throw notFound();
    }
  },
  component: function RuleRoute(): ReactElement {
    const { id } = Route.useParams();
    return (
      <ViewHost
        manifest={manifest}
        search={Route.useSearch()}
        params={{ id }}
      />
    );
  },
});
