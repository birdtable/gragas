// The element's composition (arch.ports.13): the one file that imports core's
// views. It lists the eleven rulebook views the element draws (spec S38: a host
// may name any of them), each as its search schema and its page, and hands on
// their stylesheet. No here view is listed, and none can be: the element imports no
// here module. A view's page is drawn through `draw`, which parses the search
// with the view's own schema, so the table holds each schema's type.
import { createMessages } from "@gragas/core";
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
import { createElement, type ComponentType, type ReactElement } from "react";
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
  /** The page, from a raw search: a value the schema refuses is dropped whole. */
  draw(
    query: Query,
    params: Params,
    onSearch: (next: Query) => void,
  ): ReactElement;
}

function entry<S extends Search>(manifest: Manifest<S>): ViewEntry {
  const { search, Page } = manifest;
  return {
    accepts: (key, value) =>
      key in search.shape && search.safeParse({ [key]: value }).success,
    draw: (query, params, onSearch) => {
      const parsed = search.safeParse(query);
      const chosen = parsed.success ? parsed : search.safeParse({});
      if (!chosen.success) {
        return createElement("p", { role: "alert" }, say("shell.error.search"));
      }
      return createElement(Page, {
        search: chosen.data,
        params,
        onSearch: (next: z.input<S>) => {
          const accepted = search.safeParse(next);
          if (accepted.success) onSearch(accepted.data);
        },
      });
    },
  };
}

const say = createMessages("en");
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
