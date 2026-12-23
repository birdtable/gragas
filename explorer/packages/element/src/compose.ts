// The element's composition (arch.ports.13): the one file that imports core's
// views. It lists the eleven rulebook views the element draws (spec S38: a host
// may name any of them), each as its search schema and its page, and hands on
// their stylesheet. No here view is listed, and none can be: the element imports no
// here module. A view's page is drawn through `draw`, which parses the search
// with the view's own schema, so the table holds each schema's type. The
// element's address is its host's too, so a key the schema does not have is the
// host's and is left out of the parse; a bad value under a key it has is shown
// as the error frame (web.states.6).
import { createMessages, catalogueLanguage } from "@gragas/core";
import { rulesManifest } from "@gragas/core/views";
import {
  AttentionPage,
  attentionSearchSchema,
} from "@gragas/core/views/attention";
import {
  ChangelogPage,
  changelogSearchSchema,
} from "@gragas/core/views/changelog";
import {
  CoveragePage,
  coverageSearchSchema,
} from "@gragas/core/views/coverage";
import { HealthPage } from "@gragas/core/views/health";
import {
  RelationsPage,
  relationsSearchSchema,
} from "@gragas/core/views/relations";
import {
  RulebooksPage,
  rulebooksSearchSchema,
} from "@gragas/core/views/rulebooks";
import { RulePage, ruleSearchSchema } from "@gragas/core/views/rule";
import { standingManifest } from "@gragas/core/views/standing";
import { TermsPage, termsSearchSchema } from "@gragas/core/views/terms";
import { toolsManifest } from "@gragas/core/views/tools";
export { viewStyles } from "@gragas/core/views/styles";
import {
  createElement,
  useCallback,
  useLayoutEffect,
  useRef,
  type ComponentType,
  type ReactElement,
} from "react";
import * as z from "zod";
import type { ViewId } from "./view-ids.ts";

export { isViewId, viewIds, wideViews, type ViewId } from "./view-ids.ts";

type Search = z.ZodObject<z.ZodRawShape, z.core.$strict>;
type Params = Readonly<Record<string, string>>;
type Query = Readonly<Record<string, unknown>>;

interface Manifest<S extends Search> {
  readonly search: S;
  readonly Page: ComponentType<{
    readonly search: z.output<S>;
    readonly params: Params;
    readonly onSearch?: (next: z.input<S>) => void;
  }>;
}

export interface ViewEntry {
  /** Whether the view's schema takes this one value under this key. */
  accepts(key: string, value: string): boolean;
  /** Whether the view's schema has this key; any other is the host's. */
  owns(key: string): boolean;
  /** The page, from a raw search; one it refuses is the error frame. */
  draw(
    query: Query,
    params: Params,
    onSearch: (next: Query) => void,
  ): ReactElement;
}

/** A view's row, from its search schema and its page. */
export function entry<S extends Search>(manifest: Manifest<S>): ViewEntry {
  const { search, Page } = manifest;
  const owns = (key: string): boolean => Object.hasOwn(search.shape, key);
  // The page is given one onSearch for as long as it is drawn, so a row that
  // holds it keeps what it drew across moves (react.performance.1); each call
  // goes to the handler of the last commit.
  function Drawn({
    query,
    params,
    onSearch,
  }: Readonly<{
    query: Query;
    params: Params;
    onSearch: (next: Query) => void;
  }>): ReactElement {
    const newest = useRef(onSearch);
    useLayoutEffect(() => {
      newest.current = onSearch;
    }, [onSearch]);
    const send = useCallback((next: z.input<S>): void => {
      const accepted = search.safeParse(next);
      if (accepted.success) newest.current(accepted.data);
    }, []);
    const parsed = search.safeParse(
      Object.fromEntries(Object.entries(query).filter(([key]) => owns(key))),
    );
    if (!parsed.success) {
      return createElement(
        "p",
        { role: "alert", "data-error-frame": "" },
        say("shell.error.search"),
      );
    }
    return createElement(Page, {
      search: parsed.data,
      params,
      onSearch: send,
    });
  }
  return {
    accepts: (key, value) =>
      owns(key) && search.safeParse({ [key]: value }).success,
    owns,
    draw: (query, params, onSearch) =>
      createElement(Drawn, { query, params, onSearch }),
  };
}

const say = createMessages(catalogueLanguage);
const noSearchSchema = z.strictObject({});

export const views: Readonly<Record<ViewId, ViewEntry>> = {
  rules: entry(rulesManifest),
  rule: entry({ search: ruleSearchSchema, Page: RulePage }),
  relations: entry({ search: relationsSearchSchema, Page: RelationsPage }),
  rulebooks: entry({ search: rulebooksSearchSchema, Page: RulebooksPage }),
  tools: entry(toolsManifest),
  coverage: entry({ search: coverageSearchSchema, Page: CoveragePage }),
  standing: entry(standingManifest),
  health: entry({ search: noSearchSchema, Page: HealthPage }),
  changelog: entry({ search: changelogSearchSchema, Page: ChangelogPage }),
  terms: entry({ search: termsSearchSchema, Page: TermsPage }),
  attention: entry({ search: attentionSearchSchema, Page: AttentionPage }),
};
