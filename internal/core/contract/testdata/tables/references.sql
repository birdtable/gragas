-- bindings(rule_id) -> rules(rule_id)
SELECT count(*) FROM "bindings" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- bindings(tool_id) -> tools(tool_id)
SELECT count(*) FROM "bindings" AS c WHERE c."tool_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tools" AS p WHERE p."tool_id" = c."tool_id");
-- bindings(rule_id, pair) -> example_pairs(rule_id, number)
SELECT count(*) FROM "bindings" AS c WHERE c."rule_id" IS NOT NULL AND c."pair" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "example_pairs" AS p WHERE p."rule_id" = c."rule_id" AND p."number" = c."pair");
-- decisions(supersedes) -> decisions(decision_id)
SELECT count(*) FROM "decisions" AS c WHERE c."supersedes" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "decisions" AS p WHERE p."decision_id" = c."supersedes");
-- decisions(superseded_by) -> decisions(decision_id)
SELECT count(*) FROM "decisions" AS c WHERE c."superseded_by" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "decisions" AS p WHERE p."decision_id" = c."superseded_by");
-- document_scopes(document_id) -> documents(document_id)
SELECT count(*) FROM "document_scopes" AS c WHERE c."document_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "documents" AS p WHERE p."document_id" = c."document_id");
-- document_scopes(scope_id) -> scopes(scope_id)
SELECT count(*) FROM "document_scopes" AS c WHERE c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "scopes" AS p WHERE p."scope_id" = c."scope_id");
-- document_sections(document_id) -> documents(document_id)
SELECT count(*) FROM "document_sections" AS c WHERE c."document_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "documents" AS p WHERE p."document_id" = c."document_id");
-- document_tags(document_id) -> documents(document_id)
SELECT count(*) FROM "document_tags" AS c WHERE c."document_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "documents" AS p WHERE p."document_id" = c."document_id");
-- document_tags(tag_id) -> tags(tag_id)
SELECT count(*) FROM "document_tags" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- documents(source_id) -> sources(source_id)
SELECT count(*) FROM "documents" AS c WHERE c."source_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "sources" AS p WHERE p."source_id" = c."source_id");
-- example_pairs(rule_id) -> rules(rule_id)
SELECT count(*) FROM "example_pairs" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- exemption_sources(rule_id, scope_id) -> exemptions(rule_id, scope_id)
SELECT count(*) FROM "exemption_sources" AS c WHERE c."rule_id" IS NOT NULL AND c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "exemptions" AS p WHERE p."rule_id" = c."rule_id" AND p."scope_id" = c."scope_id");
-- exemption_sources(source_id) -> sources(source_id)
SELECT count(*) FROM "exemption_sources" AS c WHERE c."source_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "sources" AS p WHERE p."source_id" = c."source_id");
-- exemptions(rule_id) -> rules(rule_id)
SELECT count(*) FROM "exemptions" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- exemptions(scope_id) -> scopes(scope_id)
SELECT count(*) FROM "exemptions" AS c WHERE c."scope_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "scopes" AS p WHERE p."scope_id" = c."scope_id");
-- rule_aliases(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_aliases" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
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
-- rule_sources(source_id) -> sources(source_id)
SELECT count(*) FROM "rule_sources" AS c WHERE c."source_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "sources" AS p WHERE p."source_id" = c."source_id");
-- rule_tags(rule_id) -> rules(rule_id)
SELECT count(*) FROM "rule_tags" AS c WHERE c."rule_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rules" AS p WHERE p."rule_id" = c."rule_id");
-- rule_tags(tag_id) -> tags(tag_id)
SELECT count(*) FROM "rule_tags" AS c WHERE c."tag_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tags" AS p WHERE p."tag_id" = c."tag_id");
-- rulebook_base_allows(other_rulebook) -> rulebook_bases(other_rulebook)
SELECT count(*) FROM "rulebook_base_allows" AS c WHERE c."other_rulebook" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "rulebook_bases" AS p WHERE p."other_rulebook" = c."other_rulebook");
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
-- tested_tools(tool_id) -> tools(tool_id)
SELECT count(*) FROM "tested_tools" AS c WHERE c."tool_id" IS NOT NULL AND NOT EXISTS (SELECT 1 FROM "tools" AS p WHERE p."tool_id" = c."tool_id");
