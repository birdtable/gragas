// react.testing.1: the standalone app's one harness. Every spec that draws the
// app, or a page inside its router, does so here; the router is the app's own
// (createAppRouter), and its types are registered by src/register.d.ts.
import { createExplorerClient, type DataSource } from "@gragas/core";
import {
  createMemoryHistory,
  RouterContextProvider,
  RouterProvider,
  type RouterHistory,
} from "@tanstack/react-router";
import { Profiler, type ReactElement } from "react";
import type { Root } from "react-dom/client";
import * as z from "zod";
import { rootIn } from "../../core/test/root.ts";
import { createAppRouter, type AppRouter } from "../src/router.tsx";

let drawn:
  Readonly<{ root: Root; router: AppRouter; host: HTMLElement }> | undefined;

type Options = Readonly<{
  source: DataSource;
  client?: ReturnType<typeof createExplorerClient>;
  /** An address kept in memory, so the page's own history is not written. */
  at?: string;
  /** Else this history, or the app's own over the page's hash. */
  history?: RouterHistory | undefined;
  embed?: boolean;
  /** Told of every commit of the app. */
  onCommit?: () => void;
}>;

function make({ source, client, at, history, embed }: Options): AppRouter {
  const kept =
    at === undefined ? history : createMemoryHistory({ initialEntries: [at] });
  return createAppRouter({
    client: client ?? createExplorerClient(),
    source,
    ...(kept === undefined ? {} : { history: kept }),
    ...(embed === undefined ? {} : { embed }),
  });
}

function attach(router: AppRouter, ui: ReactElement): AppRouter {
  const host = document.createElement("div");
  document.body.append(host);
  drawn = { root: rootIn(host, ui), router, host };
  return router;
}

const RoutesSchema = z.record(
  z.string(),
  z.looseObject({
    options: z.looseObject({ validateSearch: z.unknown() }),
  }),
);

/** Every route of the app's router, by its path, with its search schema. */
export function routes(source: DataSource): z.output<typeof RoutesSchema> {
  return RoutesSchema.parse(make({ source }).routesByPath);
}

/** The app with its providers and router, drawn into its own host. */
export function mount(options: Options): AppRouter {
  const router = make(options);
  const { onCommit = () => undefined } = options;
  return attach(
    router,
    <Profiler id="app" onRender={onCommit}>
      <RouterProvider router={router} />
    </Profiler>,
  );
}

/** One element inside the app's router, its routes loaded and not drawn. */
export async function mountInRouter(
  ui: ReactElement,
  options: Options,
): Promise<AppRouter> {
  const router = make(options);
  await router.load();
  return attach(
    router,
    <RouterContextProvider router={router}>{ui}</RouterContextProvider>,
  );
}

export function unmount(): void {
  drawn?.root.unmount();
  drawn?.router.history.destroy();
  drawn?.host.remove();
  drawn = undefined;
}
