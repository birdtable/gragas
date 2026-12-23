// Every view's story file, by view: what the views' story tests draw.
import * as attention from "../views/attention/attention.stories.tsx";
import * as changelog from "../views/changelog/changelog.stories.tsx";
import * as coverage from "../views/coverage/coverage.stories.tsx";
import * as health from "../views/health/health.stories.tsx";
import * as relations from "../views/relations/relations.stories.tsx";
import * as rule from "../views/rule/rule.stories.tsx";
import * as rulebooks from "../views/rulebooks/rulebooks.stories.tsx";
import * as rules from "../views/rules/rules-view.stories.tsx";
import * as standing from "../views/standing/standing.stories.tsx";
import * as terms from "../views/terms/terms.stories.tsx";
import * as tools from "../views/tools/tools.stories.tsx";

export const viewStories: Readonly<
  Record<string, Readonly<Record<string, unknown>>>
> = {
  attention,
  changelog,
  coverage,
  health,
  relations,
  rule,
  rulebooks,
  rules,
  standing,
  terms,
  tools,
};
