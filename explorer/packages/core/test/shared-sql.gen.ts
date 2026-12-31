// Written by gragas-generate from internal/core/contract, internal/core/link and internal/host/assets/queries/saved_queries.jsonl; edits are lost, so edit the source and run task gen.

/** Each table's columns and their DuckDB types, those of a load with a project's facts. */
export const tables: Readonly<Record<string, Readonly<Record<string, string>>>> = {
  binding_proofs: {
    rule_id: "VARCHAR",
    n: "BIGINT",
  },
  bindings: {
    rule_id: "VARCHAR",
    n: "BIGINT",
    tool_id: "VARCHAR",
    target: "VARCHAR",
    entry: "VARCHAR",
    entry_value: "JSON",
    options: "JSON",
    severity: "VARCHAR",
    reason: "VARCHAR",
    misses: "VARCHAR",
    no_tool: "VARCHAR",
    fills: "JSON",
    shown_by: "JSON",
    rung: "BIGINT",
    run_point: "VARCHAR",
    remedy: "VARCHAR",
    pair: "BIGINT",
    pair_path: "VARCHAR",
    tightens: "VARCHAR",
    checker: "VARCHAR",
    owner: "JSON",
  },
  blocked_bindings: {
    rule_id: "VARCHAR",
    n: "BIGINT",
  },
  decisions: {
    decision_id: "VARCHAR",
    title: "VARCHAR",
    text: "VARCHAR",
    rejected: "VARCHAR[]",
    cited_sources: "VARCHAR[]",
    cited_rules: "VARCHAR[]",
    cited_bindings: "VARCHAR[]",
    who: "VARCHAR",
    decided_on: "VARCHAR",
    supersedes: "VARCHAR",
    superseded_by: "VARCHAR",
    position: "BIGINT",
  },
  dimensions: {
    dimension_id: "VARCHAR",
    description: "VARCHAR",
    when_missing: "VARCHAR",
  },
  document_scopes: {
    document_id: "VARCHAR",
    scope_id: "VARCHAR",
  },
  document_sections: {
    document_id: "VARCHAR",
    n: "BIGINT",
    heading: "VARCHAR",
    body: "VARCHAR",
  },
  document_tags: {
    document_id: "VARCHAR",
    tag_id: "VARCHAR",
  },
  documents: {
    document_id: "VARCHAR",
    source_id: "VARCHAR",
    title: "VARCHAR",
  },
  entry_conflicts: {
    n: "BIGINT",
    rule_id: "VARCHAR",
    tool: "VARCHAR",
    target: "VARCHAR",
    key: "VARCHAR",
    differs: "VARCHAR[]",
    message: "VARCHAR",
    fix: "VARCHAR",
  },
  example_pairs: {
    rule_id: "VARCHAR",
    number: "BIGINT",
    target: "VARCHAR",
  },
  exemption_sources: {
    rule_id: "VARCHAR",
    scope_id: "VARCHAR",
    n: "BIGINT",
    source_id: "VARCHAR",
    location: "VARCHAR",
    says: "VARCHAR",
  },
  exemptions: {
    rule_id: "VARCHAR",
    scope_id: "VARCHAR",
    reason: "VARCHAR",
  },
  file_tags: {
    path: "VARCHAR",
    tag_id: "VARCHAR",
    matcher_id: "BIGINT",
    evidence: "VARCHAR",
  },
  files: {
    path: "VARCHAR",
    package_id: "BIGINT",
  },
  glob_files: {
    pattern: "VARCHAR",
    path: "VARCHAR",
  },
  lock: {
    only_row: "BIGINT",
    format: "BIGINT",
    release: "VARCHAR",
    version: "VARCHAR",
    fingerprint: "VARCHAR",
    commit: "VARCHAR",
  },
  lock_files: {
    path: "VARCHAR",
    digest: "VARCHAR",
  },
  lock_plugins: {
    name: "VARCHAR",
    version: "VARCHAR",
    digest: "VARCHAR",
  },
  lock_tools: {
    path: "VARCHAR",
    digest: "VARCHAR",
  },
  package_tags: {
    package_id: "BIGINT",
    tag_id: "VARCHAR",
    matcher_id: "BIGINT",
    evidence: "VARCHAR",
  },
  packages: {
    package_id: "BIGINT",
    path: "VARCHAR",
  },
  places: {
    place_id: "VARCHAR",
    shape: "VARCHAR",
    line: "VARCHAR",
    example: "JSON",
    exempts: "BOOLEAN",
    one: "BOOLEAN",
    own_groups: "BOOLEAN",
  },
  project_holds: {
    project: "VARCHAR",
    body: "JSON",
  },
  proof_cells: {
    rule_id: "VARCHAR",
    tool_id: "VARCHAR",
    target: "VARCHAR",
    entry: "VARCHAR",
    tool_version: "VARCHAR",
    rung: "BIGINT",
    result: "VARCHAR",
  },
  row_rulebooks: {
    table_name: "VARCHAR",
    row_id: "VARCHAR",
    rulebook: "VARCHAR",
    content: "JSON",
  },
  rule_aliases: {
    alias: "VARCHAR",
    rule_id: "VARCHAR",
  },
  rule_answers: {
    package_id: "BIGINT",
    rule_id: "VARCHAR",
    verdict: "VARCHAR",
    reason: "VARCHAR",
  },
  rule_globs: {
    package_id: "BIGINT",
    rule_id: "VARCHAR",
    pattern: "VARCHAR",
    is_exemption: "BOOLEAN",
  },
  rule_history: {
    rule_id: "VARCHAR",
    number: "BIGINT",
    kind: "VARCHAR",
    at: "VARCHAR",
    who: "VARCHAR",
    plan: "VARCHAR",
    decision: "VARCHAR",
    status_after: "VARCHAR",
  },
  rule_reasoning: {
    rule_id: "VARCHAR",
    definition: "VARCHAR",
    pros: "VARCHAR[]",
    cons: "VARCHAR[]",
    decision: "VARCHAR",
  },
  rule_relations: {
    rule_id: "VARCHAR",
    related_rule_id: "VARCHAR",
    relation: "VARCHAR",
  },
  rule_scopes: {
    rule_id: "VARCHAR",
    scope_id: "VARCHAR",
  },
  rule_sources: {
    rule_id: "VARCHAR",
    n: "BIGINT",
    source_id: "VARCHAR",
    backs: "VARCHAR",
    location: "VARCHAR",
    says: "VARCHAR",
  },
  rule_tags: {
    rule_id: "VARCHAR",
    tag_id: "VARCHAR",
  },
  rule_trials: {
    rule_id: "VARCHAR",
    version: "VARCHAR",
    number: "BIGINT",
  },
  rulebook: {
    only_row: "BIGINT",
    rule_file_dimensions: "VARCHAR[]",
    contract: "BIGINT",
    language: "VARCHAR",
    kind: "VARCHAR",
    name: "VARCHAR",
    version: "VARCHAR",
    min_engine: "VARCHAR",
    docs_url: "VARCHAR",
    explorer_url: "VARCHAR",
    docs_profile: "VARCHAR",
    statement_words: "BIGINT",
    reasoning_words: "BIGINT",
    contribution: "VARCHAR",
    checker_second_reviewer: "BOOLEAN",
    checker_proof: "VARCHAR",
    decision_required: "BOOLEAN",
    trial_releases: "BIGINT",
    review_days: "BIGINT",
    presets_in_tree: "BOOLEAN",
    private: "BOOLEAN",
    size_guard_tokens: "BIGINT",
    copy_threshold_rows: "BIGINT",
    agents_max_file_bytes: "BIGINT",
    review_max_file_bytes: "BIGINT",
    require: "VARCHAR[]",
    lock: "VARCHAR[]",
    licence_rules: "VARCHAR",
    licence_checker_code: "VARCHAR",
    licence_presets: "VARCHAR",
  },
  rulebook_allows: {
    rule_id: "VARCHAR",
    project: "VARCHAR",
    reason: "VARCHAR",
    until_day: "VARCHAR",
    owner: "VARCHAR",
    approved_by: "VARCHAR",
    review_by: "VARCHAR",
  },
  rulebook_base: {
    only_row: "BIGINT",
    other_rulebook: "VARCHAR",
    version: "VARCHAR",
    source: "VARCHAR",
    fingerprint: "VARCHAR",
    publishers: "VARCHAR[]",
  },
  rulebook_base_allows: {
    other_rulebook: "VARCHAR",
    rule_id: "VARCHAR",
    project: "VARCHAR",
    reason: "VARCHAR",
    until_day: "VARCHAR",
    owner: "VARCHAR",
    approved_by: "VARCHAR",
    review_by: "VARCHAR",
  },
  rulebook_bases: {
    other_rulebook: "VARCHAR",
    version: "VARCHAR",
    fingerprint: "VARCHAR",
    lock: "VARCHAR[]",
    require: "VARCHAR[]",
    require_rules: "VARCHAR[]",
  },
  rulebook_owners: {
    owner_id: "VARCHAR",
    checker_publishers: "BOOLEAN",
  },
  rules: {
    rule_id: "VARCHAR",
    statement: "VARCHAR",
    strength: "VARCHAR",
    status: "VARCHAR",
    origin: "VARCHAR",
    replaced_by_rule_id: "VARCHAR",
    review_by: "VARCHAR",
    zero_by: "VARCHAR",
    files: "VARCHAR[]",
    from_rulebook: "VARCHAR",
    level: "VARCHAR",
  },
  saved_queries: {
    name: "VARCHAR",
    description: "VARCHAR",
    sql: "VARCHAR",
  },
  scope_tags: {
    scope_id: "VARCHAR",
    tag_id: "VARCHAR",
    is_excluded: "BOOLEAN",
  },
  scopes: {
    scope_id: "VARCHAR",
    description: "VARCHAR",
  },
  sources: {
    source_id: "VARCHAR",
    kind: "VARCHAR",
    title: "VARCHAR",
    locator: "VARCHAR",
    attribution: "VARCHAR",
    verified: "VARCHAR",
  },
  tag_matchers: {
    matcher_id: "BIGINT",
    tag_id: "VARCHAR",
    matcher_kind: "VARCHAR",
    pattern: "VARCHAR",
    name: "VARCHAR",
  },
  tag_relations: {
    tag_id: "VARCHAR",
    related_tag_id: "VARCHAR",
    relation: "VARCHAR",
  },
  tag_terms: {
    tag_id: "VARCHAR",
    term: "VARCHAR",
  },
  tags: {
    tag_id: "VARCHAR",
    dimension_id: "VARCHAR",
    description: "VARCHAR",
    position: "BIGINT",
    name: "VARCHAR",
    line: "VARCHAR",
  },
  terms: {
    term_id: "VARCHAR",
    definition: "VARCHAR",
    literal: "VARCHAR",
    status: "VARCHAR",
  },
  tested_adapters: {
    name: "VARCHAR",
    version: "VARCHAR",
  },
  tested_plugins: {
    name: "VARCHAR",
    version: "VARCHAR",
  },
  tested_tools: {
    tool_id: "VARCHAR",
    version: "VARCHAR",
  },
  tools: {
    tool_id: "VARCHAR",
    description: "VARCHAR",
    hand_written_presets: "BOOLEAN",
    parts: "VARCHAR[]",
  },
  words: {
    item_id: "VARCHAR",
    word: "VARCHAR",
    occurrences: "BIGINT",
  },
};

/** The column of a table that the database numbers, in line order, so no file holds it. */
export const numbered: Readonly<Record<string, string>> = {
  packages: "package_id",
  tag_matchers: "matcher_id",
};

/** The views in the order they are made: each reads only those before it. */
export const views: readonly { readonly name: string; readonly sql: string }[] = [
  {
    "name": "rule_standing",
    "sql": "SELECT r.rule_id, r.status, r.strength,\n  CASE WHEN r.status IN ('proposed', 'retired') THEN r.status\n       WHEN count(*) FILTER (WHERE h.is_proven\n         AND (NOT h.is_weak OR r.status <> 'active' OR r.strength <> 'must')) > 0 THEN 'enforced'\n       WHEN count(*) FILTER (WHERE h.is_reviewed) > 0 THEN 'reviewed'\n       WHEN r.strength = 'may' THEN 'advisory'\n       ELSE 'planned' END AS standing,\n  r.status = 'trial' AS is_trial,\n  r.status IN ('active', 'trial') AND count(*) FILTER (WHERE h.is_blocked) > 0 AS is_blocked,\n  r.status IN ('active', 'trial') AND count(*) FILTER (WHERE h.is_unproven) > 0 AS is_unproven,\n  r.status = 'active' AND r.strength = 'must' AND count(*) FILTER (WHERE h.is_proven) > 0\n    AND count(*) FILTER (WHERE h.is_proven AND NOT h.is_weak) = 0 AS is_warns\nFROM rules r LEFT JOIN (\n  SELECT b.rule_id,\n    b.severity IN ('warning', 'info') AS is_weak,\n    b.severity <> 'off' AND b.rung < 6 AND k.n IS NOT NULL AS is_blocked,\n    b.severity <> 'off' AND b.rung < 6 AND k.n IS NULL AND p.n IS NOT NULL AS is_proven,\n    b.severity <> 'off' AND b.rung = 6 AND e.number IS NOT NULL AS is_reviewed,\n    b.severity <> 'off' AND CASE WHEN b.rung = 6 THEN e.number IS NULL ELSE k.n IS NULL AND p.n IS NULL END AS is_unproven\n  FROM bindings b\n  LEFT JOIN blocked_bindings k ON k.rule_id = b.rule_id AND k.n = b.n\n  LEFT JOIN binding_proofs p ON p.rule_id = b.rule_id AND p.n = b.n\n  LEFT JOIN example_pairs e ON e.rule_id = b.rule_id AND e.number = b.pair\n) h USING (rule_id)\nGROUP BY r.rule_id, r.status, r.strength"
  },
  {
    "name": "rules_in_force",
    "sql": "SELECT rule_id, strength FROM rules WHERE status IN ('active', 'trial')"
  },
  {
    "name": "tag_levels",
    "sql": "SELECT t.tag_id, coalesce(bool_or(m.matcher_kind = 'path'), false) AS is_file,\n  CASE WHEN bool_or(m.matcher_kind = 'path') THEN 'path' ELSE t.dimension_id END AS field\nFROM tags t LEFT JOIN tag_matchers m USING (tag_id) GROUP BY t.tag_id, t.dimension_id"
  },
  {
    "name": "tag_closure",
    "sql": "WITH RECURSIVE c (tag_id, implied_tag_id) AS (\n  SELECT tag_id, related_tag_id FROM tag_relations WHERE relation = 'implies'\n  UNION SELECT c.tag_id, r.related_tag_id FROM c JOIN tag_relations r ON r.tag_id = c.implied_tag_id AND r.relation = 'implies')\nSELECT * FROM c"
  },
  {
    "name": "rule_packages",
    "sql": "SELECT a.package_id, a.rule_id\nFROM rule_answers a JOIN rules_in_force r USING (rule_id)\nWHERE a.verdict = 'applies'"
  },
  {
    "name": "package_rules",
    "sql": "SELECT a.package_id, a.rule_id, s.scope_id\nFROM rule_answers a JOIN rules_in_force r USING (rule_id) LEFT JOIN rule_scopes s USING (rule_id)\nWHERE a.verdict = 'applies'"
  },
  {
    "name": "file_rules",
    "sql": "SELECT h.path, h.rule_id, h.scope_id FROM (\n  SELECT f.path, p.package_id, p.rule_id, p.scope_id\n  FROM files f JOIN (SELECT * FROM package_rules q WHERE NOT EXISTS\n      (SELECT 1 FROM rule_globs g WHERE g.package_id = q.package_id AND g.rule_id = q.rule_id AND NOT g.is_exemption)) p USING (package_id)\n  UNION ALL\n  SELECT m.path, p.package_id, p.rule_id, p.scope_id\n  FROM (SELECT g.package_id, g.rule_id, m.path FROM rule_globs g\n    JOIN (SELECT package_id, rule_id, count(*) AS globs FROM rule_globs WHERE NOT is_exemption GROUP BY package_id, rule_id) n USING (package_id, rule_id)\n    JOIN glob_files m USING (pattern) WHERE NOT g.is_exemption AND n.globs = 1\n    UNION ALL SELECT DISTINCT g.package_id, g.rule_id, m.path FROM rule_globs g\n    JOIN (SELECT package_id, rule_id, count(*) AS globs FROM rule_globs WHERE NOT is_exemption GROUP BY package_id, rule_id) n USING (package_id, rule_id)\n    JOIN glob_files m USING (pattern) WHERE NOT g.is_exemption AND n.globs > 1) m\n  JOIN package_rules p USING (package_id, rule_id) JOIN files f USING (path, package_id)) h\nWHERE NOT EXISTS (SELECT 1 FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = h.package_id AND g.rule_id = h.rule_id AND g.is_exemption AND m.path = h.path)"
  },
  {
    "name": "proposed_rule_packages",
    "sql": "SELECT a.package_id, a.rule_id\nFROM rule_answers a JOIN (SELECT rule_id FROM rules WHERE status = 'proposed') r USING (rule_id)\nWHERE a.verdict = 'applies'"
  },
  {
    "name": "proposed_package_rules",
    "sql": "SELECT a.package_id, a.rule_id, s.scope_id\nFROM rule_answers a JOIN (SELECT rule_id FROM rules WHERE status = 'proposed') r USING (rule_id) LEFT JOIN rule_scopes s USING (rule_id)\nWHERE a.verdict = 'applies'"
  },
  {
    "name": "proposed_file_rules",
    "sql": "SELECT h.path, h.rule_id, h.scope_id FROM (\n  SELECT f.path, p.package_id, p.rule_id, p.scope_id\n  FROM files f JOIN (SELECT * FROM proposed_package_rules q WHERE NOT EXISTS\n      (SELECT 1 FROM rule_globs g WHERE g.package_id = q.package_id AND g.rule_id = q.rule_id AND NOT g.is_exemption)) p USING (package_id)\n  UNION ALL\n  SELECT m.path, p.package_id, p.rule_id, p.scope_id\n  FROM (SELECT g.package_id, g.rule_id, m.path FROM rule_globs g\n    JOIN (SELECT package_id, rule_id, count(*) AS globs FROM rule_globs WHERE NOT is_exemption GROUP BY package_id, rule_id) n USING (package_id, rule_id)\n    JOIN glob_files m USING (pattern) WHERE NOT g.is_exemption AND n.globs = 1\n    UNION ALL SELECT DISTINCT g.package_id, g.rule_id, m.path FROM rule_globs g\n    JOIN (SELECT package_id, rule_id, count(*) AS globs FROM rule_globs WHERE NOT is_exemption GROUP BY package_id, rule_id) n USING (package_id, rule_id)\n    JOIN glob_files m USING (pattern) WHERE NOT g.is_exemption AND n.globs > 1) m\n  JOIN proposed_package_rules p USING (package_id, rule_id) JOIN files f USING (path, package_id)) h\nWHERE NOT EXISTS (SELECT 1 FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = h.package_id AND g.rule_id = h.rule_id AND g.is_exemption AND m.path = h.path)"
  },
  {
    "name": "rule_file_groups",
    "sql": "WITH of_packages AS (SELECT DISTINCT rule_id FROM rule_scopes WHERE rule_id NOT IN (SELECT rule_id FROM rule_globs WHERE NOT is_exemption)), reached AS (SELECT DISTINCT rule_id, scope_id FROM file_rules), told AS (SELECT rule_id, scope_id FROM reached WHERE rule_id NOT IN (SELECT rule_id FROM of_packages)), asked AS (SELECT o.rule_id, coalesce(string_agg(t.tag_id, chr(10) ORDER BY t.tag_id) FILTER (WHERE NOT t.is_excluded), '') AS tags, coalesce(string_agg(t.tag_id, chr(10) ORDER BY t.tag_id) FILTER (WHERE t.is_excluded), '') AS excluded FROM told o LEFT JOIN (SELECT s.scope_id, s.tag_id, s.is_excluded FROM scope_tags s JOIN tag_levels l ON l.tag_id = s.tag_id AND l.field = 'path') t ON t.scope_id = o.scope_id GROUP BY o.rule_id, o.scope_id), grouped AS (SELECT DISTINCT split_part(regexp_replace(rule_id, '^.*:', ''), '.', 1) AS part, tags, excluded, rule_id FROM asked), of_tags AS (SELECT g.tags, string_agg(DISTINCT m.pattern, chr(10) ORDER BY m.pattern) AS patterns FROM (SELECT DISTINCT tags FROM grouped) g JOIN tag_matchers m ON m.matcher_kind = 'path' AND list_contains(string_split(g.tags, chr(10)), m.tag_id) GROUP BY g.tags), folders AS (SELECT t.tag_id AS part, CASE WHEN p.path = '.' THEN '**' ELSE p.path || '/' || '**' END AS pattern FROM packages p JOIN (SELECT package_id, tag_id FROM package_tags UNION SELECT d.package_id, c.implied_tag_id FROM package_tags d JOIN tag_closure c USING (tag_id)) t USING (package_id) JOIN tag_levels l ON l.tag_id = t.tag_id AND l.field = 'part'), whole AS (SELECT part, CASE WHEN bool_or(pattern = '**') THEN '**' ELSE string_agg(DISTINCT pattern, chr(10) ORDER BY pattern) END AS patterns FROM folders GROUP BY part) SELECT g.rule_id, g.part, g.tags, g.excluded, coalesce(o.patterns, w.patterns) AS patterns FROM grouped g JOIN whole w ON w.part = g.part LEFT JOIN of_tags o ON o.tags = g.tags"
  }
]
;

/** The saved queries gragas ships. */
export const savedQueries: readonly { readonly name: string; readonly description: string; readonly sql: string }[] = [
  {
    "name": "agent-rules",
    "description": "the rules in force that no tool is proven to check, each under the part and the file tags its scope asks for, with the patterns that attach them",
    "sql": "SELECT coalesce(o.rulebook, b.name, 'rules') AS rulebook, g.part, g.tags, g.excluded, g.patterns, g.rule_id, regexp_replace(u.statement, '\\s+', ' ', 'g') AS statement, CASE WHEN o.rulebook IS NULL THEN coalesce(b.docs_url, '') ELSE coalesce(d.content->>'$.docs_url', '') END AS docs_url FROM rule_file_groups g JOIN rules u USING (rule_id) LEFT JOIN rulebook b ON true LEFT JOIN row_rulebooks o ON o.table_name = 'rules' AND o.row_id = g.rule_id AND regexp_replace(g.rule_id, ':[^:]*$', '') = o.rulebook LEFT JOIN row_rulebooks d ON d.table_name = 'rulebook' AND d.row_id = o.rulebook WHERE g.rule_id NOT IN (SELECT rule_id FROM rule_standing WHERE standing = 'enforced') ORDER BY g.part, rulebook, g.tags, g.excluded, g.rule_id"
  },
  {
    "name": "agent-index",
    "description": "the subjects of the rules in force for the project, each with how many of its rules no tool is proven to check",
    "sql": "WITH of_packages AS (SELECT DISTINCT rule_id FROM rule_scopes WHERE rule_id NOT IN (SELECT rule_id FROM rule_globs WHERE NOT is_exemption)), reached AS (SELECT DISTINCT rule_id FROM file_rules), applying AS (SELECT rule_id FROM reached UNION SELECT rule_id FROM package_rules WHERE rule_id IN (SELECT rule_id FROM of_packages)), held AS (SELECT a.rule_id, s.standing = 'enforced' AS checked, a.rule_id IN (SELECT rule_id FROM of_packages) AS repository FROM applying a JOIN rule_standing s ON s.rule_id = a.rule_id) SELECT coalesce(t.dimension_id, '') AS dimension, coalesce(t.tag_id, '') AS tag, count(*) AS rules, count(*) FILTER (WHERE NOT h.checked) AS unchecked, EXISTS (SELECT 1 FROM document_tags d WHERE d.tag_id = t.tag_id) AS guide, h.repository, coalesce(string_agg(h.rule_id || ': ' || regexp_replace(u.statement, '\\s+', ' ', 'g'), chr(10) ORDER BY h.rule_id) FILTER (WHERE NOT h.checked), '') AS open FROM held h JOIN rules u USING (rule_id) LEFT JOIN rule_tags r USING (rule_id) LEFT JOIN tags t ON t.tag_id = r.tag_id GROUP BY t.dimension_id, t.tag_id, h.repository ORDER BY h.repository, dimension, tag"
  },
  {
    "name": "find",
    "description": "the five rules that apply here and match some words best",
    "sql": "SELECT w.item_id AS rule_id, w.length, w.held, w.items, w.total, r.statement FROM (SELECT item_id, CAST(sum(occurrences) AS BIGINT) AS length, string_agg(word || ' ' || occurrences, ' ') FILTER (WHERE list_contains(regexp_extract_all(lower($words), '[\\p{L}\\p{N}]+'), word)) AS held, count(*) OVER () AS items, CAST(sum(sum(occurrences)) OVER () AS BIGINT) AS total FROM words GROUP BY item_id QUALIFY held IS NOT NULL) w JOIN rules r ON r.rule_id = w.item_id WHERE w.item_id IN (SELECT rule_id FROM rules_in_force) AND w.item_id IN (SELECT rule_id FROM package_rules)"
  },
  {
    "name": "review-rules",
    "description": "the rules in force that a review holds, those a tool checks too marked so, each review question with when it applies and the number of its example pair; review-rules-for-files answers it for files",
    "sql": "SELECT s.rule_id, b.entry AS question, coalesce(CAST(b.entry_value AS VARCHAR), '') AS applies, CAST(b.pair AS BIGINT) AS pair, s.standing = 'enforced' AS tool_checked FROM rule_standing s JOIN rules_in_force f USING (rule_id) JOIN bindings b ON b.rule_id = s.rule_id AND b.rung = 6 AND b.severity <> 'off' JOIN example_pairs e ON e.rule_id = b.rule_id AND e.number = b.pair WHERE s.rule_id IN (SELECT rule_id FROM package_rules) ORDER BY s.rule_id, b.n"
  },
  {
    "name": "review-rules-for-files",
    "description": "for each file given, the rules a review holds there, each question with when it applies, less a rule whose own files do not match it; review-rules lists those of the whole project",
    "sql": "WITH asked AS (SELECT DISTINCT unnest($files) AS path), held AS (SELECT DISTINCT a.path, f.rule_id FROM asked a JOIN file_rules f USING (path) JOIN rules r USING (rule_id) WHERE coalesce(len(r.files), 0) = 0 OR list_contains(r.files, 'repository') OR EXISTS (SELECT 1 FROM glob_files g WHERE g.path = a.path AND list_contains(r.files, g.pattern))) SELECT h.path, h.rule_id, b.entry AS question, coalesce(CAST(b.entry_value AS VARCHAR), '') AS applies, s.standing = 'enforced' AS tool_checked FROM held h JOIN rule_standing s USING (rule_id) JOIN bindings b ON b.rule_id = h.rule_id AND b.rung = 6 AND b.severity <> 'off' JOIN example_pairs e ON e.rule_id = b.rule_id AND e.number = b.pair ORDER BY h.path, h.rule_id, b.n"
  },
  {
    "name": "rules-for-files",
    "description": "the rules in force for some files, each under every scope that held; with all, the proposed rules too",
    "sql": "WITH asked AS (SELECT DISTINCT unnest($files) AS path), held AS (SELECT a.path, r.rule_id, r.scope_id, CASE WHEN r.scope_id IS NOT NULL AND r.rule_id NOT IN (SELECT rule_id FROM rule_globs WHERE NOT is_exemption) THEN 'package' ELSE 'file' END AS level FROM asked a JOIN (SELECT * FROM file_rules WHERE list_contains($files, path)) r USING (path) UNION ALL SELECT a.path, r.rule_id, r.scope_id, CASE WHEN r.scope_id IS NOT NULL AND r.rule_id NOT IN (SELECT rule_id FROM rule_globs WHERE NOT is_exemption) THEN 'package' ELSE 'file' END AS level FROM asked a JOIN (SELECT * FROM proposed_file_rules WHERE list_contains($files, path)) r USING (path) WHERE CAST($all AS BOOLEAN)), exempted AS (SELECT h.path, h.rule_id, e.scope_id, regexp_replace(e.reason, '\\s+', ' ', 'g') AS reason, string_agg(m.pattern, ', ' ORDER BY m.pattern) AS paths FROM (SELECT DISTINCT path, rule_id FROM held) h JOIN exemptions e USING (rule_id) JOIN scope_tags t ON t.scope_id = e.scope_id AND NOT t.is_excluded JOIN tag_matchers m ON m.tag_id = t.tag_id AND m.matcher_kind = 'path' GROUP BY h.path, h.rule_id, e.scope_id, e.reason), excepted AS (SELECT path, rule_id, string_agg(paths, chr(10) ORDER BY scope_id, reason, paths) AS except_in, string_agg(reason, chr(10) ORDER BY scope_id, reason, paths) AS because FROM exempted GROUP BY path, rule_id) SELECT h.path, h.rule_id, u.statement, coalesce(h.scope_id, '(no scope)') AS scope_id, h.level, coalesce(s.description, 'rules with no scope, which apply wherever their part is') AS description, coalesce((SELECT string_agg(t.tag_id, chr(10) ORDER BY t.tag_id) FROM scope_tags t WHERE t.scope_id = h.scope_id AND NOT t.is_excluded), '') AS tags, CASE WHEN u.status = 'proposed' THEN 'proposed' ELSE '' END AS proposed, coalesce(x.except_in, '') AS except_in, coalesce(x.because, '') AS because FROM held h JOIN rules u USING (rule_id) LEFT JOIN scopes s USING (scope_id) LEFT JOIN excepted x ON x.path = h.path AND x.rule_id = h.rule_id ORDER BY h.path, h.level, scope_id, h.rule_id"
  }
]
;
