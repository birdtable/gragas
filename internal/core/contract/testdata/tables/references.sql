-- bindings(rule_id) -> rules(rule_id)
SELECT count(*) FROM "bindings" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- bindings(tool_id) -> tools(tool_id)
SELECT count(*) FROM "bindings" AS c WHERE c."tool_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tools" AS p WHERE p."tool_id" = c."tool_id");
-- bindings(rule_id, pair) -> example_pairs(rule_id, number)
SELECT count(*) FROM "bindings" AS c WHERE c."rule_id" IS NOT NULL AND c."pair" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "example_pairs" AS p WHERE p."rule_id" = c."rule_id" AND p."number" = c."pair");
-- example_pairs(rule_id) -> rules(rule_id)
SELECT count(*) FROM "example_pairs" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- exemption_sources(rule_id, scope_id) -> exemptions(rule_id, scope_id)
SELECT count(*) FROM "exemption_sources" AS c WHERE c."rule_id" IS NOT NULL AND c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "exemptions" AS p WHERE p."rule_id" = c."rule_id" AND p."scope_id" = c."scope_id");
-- exemptions(rule_id) -> rules(rule_id)
SELECT count(*) FROM "exemptions" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- exemptions(scope_id) -> scopes(scope_id)
SELECT count(*) FROM "exemptions" AS c WHERE c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "scopes" AS p WHERE p."scope_id" = c."scope_id");
-- rule_reasoning(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_reasoning" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_relations(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_relations" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_relations(related_rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_relations" AS c WHERE c."related_rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."related_rule_id");
-- rule_scopes(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_scopes" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_scopes(scope_id) -> scopes(scope_id)
SELECT count(*) FROM "rule_scopes" AS c WHERE c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "scopes" AS p WHERE p."scope_id" = c."scope_id");
-- rule_sources(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_sources" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_tags(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_tags" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_tags(tag_id) -> tags(tag_id)
SELECT count(*) FROM "rule_tags" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- rules(replaced_by_rule_id) -> rules(rule_id)
SELECT count(*) FROM "rules" AS c WHERE c."replaced_by_rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."replaced_by_rule_id");
-- scope_tags(scope_id) -> scopes(scope_id)
SELECT count(*) FROM "scope_tags" AS c WHERE c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "scopes" AS p WHERE p."scope_id" = c."scope_id");
-- scope_tags(tag_id) -> tags(tag_id)
SELECT count(*) FROM "scope_tags" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- tag_matchers(tag_id) -> tags(tag_id)
SELECT count(*) FROM "tag_matchers" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- tag_relations(tag_id) -> tags(tag_id)
SELECT count(*) FROM "tag_relations" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- tag_relations(related_tag_id) -> tags(tag_id)
SELECT count(*) FROM "tag_relations" AS c WHERE c."related_tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."related_tag_id");
-- tag_terms(tag_id) -> tags(tag_id)
SELECT count(*) FROM "tag_terms" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- tags(dimension_id) -> dimensions(dimension_id)
SELECT count(*) FROM "tags" AS c WHERE c."dimension_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "dimensions" AS p WHERE p."dimension_id" = c."dimension_id");
