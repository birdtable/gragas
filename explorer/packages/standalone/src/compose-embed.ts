// The iframe entry's one composition file (A53, arch.ports.13): the eleven
// rulebook views and no here. It never imports compose.ts, which will carry
// the here view, so nothing of that view can reach this entry's output; the
// embed build swaps this file in where the routes name compose.ts, and the
// gate's module listing holds compose.ts out (test/iframe-modules.test.ts).
// compose.test.ts holds its rows to compose.ts's, one for one.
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
import { HereUnavailablePage } from "./here-absent.tsx";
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
