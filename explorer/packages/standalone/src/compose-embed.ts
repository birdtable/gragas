// The iframe entry's one composition file (A53, arch.ports.13): the eleven
// rulebook views and no here. It never imports compose.ts, which will carry
// the here view, so nothing of that view can reach this entry's output; the
// embed build swaps this file in where the routes name compose.ts, and the
// gate's module listing holds compose.ts out (test/iframe-modules.test.ts).
// compose.test.ts holds its rows to compose.ts's, one for one.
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
import { TermsPage, termsSearchSchema } from "@gragas/core/views/terms";
import { standingManifest } from "@gragas/core/views/standing";
import { toolsManifest } from "@gragas/core/views/tools";
import { HereUnavailablePage } from "./here-absent.tsx";
import { defineView, noSearchSchema } from "./manifest.ts";
import { viewIds, type ViewId } from "./views.ts";

export const manifests = {
  rules: defineView(rulesManifest),
  rule: defineView({ search: ruleSearchSchema, Page: RulePage }),
  relations: defineView({
    search: relationsSearchSchema,
    Page: RelationsPage,
  }),
  rulebooks: defineView({
    search: rulebooksSearchSchema,
    Page: RulebooksPage,
  }),
  tools: defineView(toolsManifest),
  coverage: defineView({ search: coverageSearchSchema, Page: CoveragePage }),
  standing: defineView(standingManifest),
  health: defineView({ search: noSearchSchema, Page: HealthPage }),
  changelog: defineView({
    search: changelogSearchSchema,
    Page: ChangelogPage,
  }),
  terms: defineView({ search: termsSearchSchema, Page: TermsPage }),
  attention: defineView({ search: attentionSearchSchema, Page: AttentionPage }),
} as const satisfies Readonly<Record<ViewId, unknown>>;

/** The page at #/here: the here view is not in this packaging (S38). */
export const here = defineView({
  search: noSearchSchema,
  Page: HereUnavailablePage,
});

/** The iframe entry reads no report: here is not in it (S38). */
export const readsReport = false;

/** The views whose pages have landed. */
export const registered: readonly ViewId[] = viewIds.filter(
  (id) => manifests[id].placeholder !== true,
);
