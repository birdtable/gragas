// The one file that imports every view's manifest (arch.ports.13):
// a view's row is `defineView(<its manifest>)`, imported from core's views,
// and its route takes the same manifest (react.routing.11). The test holds the
// rows against the folders of core/views.
import { rulesManifest } from "@gragas/core/views";
import { attentionManifest } from "@gragas/core/views/attention";
import { changelogManifest } from "@gragas/core/views/changelog";
import { coverageManifest } from "@gragas/core/views/coverage";
import { healthManifest } from "@gragas/core/views/health";
import { relationsManifest } from "@gragas/core/views/relations";
import { rulebooksManifest } from "@gragas/core/views/rulebooks";
import { ruleManifest } from "@gragas/core/views/rule";
import { termsManifest } from "@gragas/core/views/terms";
import { standingManifest } from "@gragas/core/views/standing";
import { toolsManifest } from "@gragas/core/views/tools";
import { HerePage } from "./here/here.container.tsx";
import { defineView, noSearchSchema } from "./manifest.ts";
import { viewIds, type ViewId } from "./views.ts";

export const manifests = {
  rules: defineView(rulesManifest),
  rule: defineView(ruleManifest),
  relations: defineView(relationsManifest),
  rulebooks: defineView(rulebooksManifest),
  tools: defineView(toolsManifest),
  coverage: defineView(coverageManifest),
  standing: defineView(standingManifest),
  health: defineView(healthManifest),
  changelog: defineView(changelogManifest),
  terms: defineView(termsManifest),
  attention: defineView(attentionManifest),
} as const satisfies Readonly<Record<ViewId, unknown>>;

/**
 * The page at #/here: the here view, which the standalone entry alone carries
 * (A53, S38). compose-embed.ts holds its absence in this row's place.
 */
export const here = defineView({
  search: noSearchSchema,
  Page: HerePage,
});

/** The standalone entry reads the project's report.json beside the rows. */
export const readsReport = true;

/** The views whose pages have landed. */
export const registered: readonly ViewId[] = viewIds.filter(
  (id) => manifests[id].placeholder !== true,
);
