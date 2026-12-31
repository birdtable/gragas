CREATE TABLE IF NOT EXISTS bindings (
  rule_id TEXT NOT NULL,
  n INTEGER NOT NULL CHECK (n >= 1),
  tool_id TEXT NOT NULL,
  target TEXT NOT NULL CHECK (target <> ''),
  entry TEXT NOT NULL CHECK (entry <> ''),
  entry_value TEXT,
  options TEXT,
  severity TEXT NOT NULL CHECK (severity IN ('error', 'warning', 'info', 'off')),
  reason TEXT CHECK (reason IS NULL OR (reason <> '' AND severity = 'off')),
  misses TEXT CHECK (misses IS NULL OR (misses <> '' AND severity <> 'off')),
  no_tool TEXT CHECK (no_tool IS NULL OR no_tool <> ''),
  fills TEXT,
  shown_by TEXT,
  rung INTEGER NOT NULL CHECK (rung >= 0 AND rung <= 6),
  run_point TEXT NOT NULL CHECK (run_point IN ('edit', 'commit', 'push', 'land', 'review', 'release', 'deploy')),
  remedy TEXT CHECK (remedy <> ''),
  pair INTEGER CHECK (pair >= 1),
  pair_path TEXT CHECK (pair_path <> ''),
  tightens TEXT CHECK (tightens <> ''),
  checker TEXT CHECK (checker <> ''),
  owner TEXT,
  PRIMARY KEY (rule_id, n),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (tool_id) REFERENCES tools (tool_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (rule_id, pair) REFERENCES example_pairs (rule_id, number) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX IF NOT EXISTS bindings_entry ON bindings (rule_id, tool_id, target, entry);
CREATE TABLE IF NOT EXISTS decisions (
  decision_id TEXT NOT NULL CHECK (decision_id <> ''),
  title TEXT NOT NULL CHECK (title <> ''),
  text TEXT NOT NULL CHECK (text <> ''),
  rejected TEXT NOT NULL,
  cited_sources TEXT NOT NULL,
  cited_rules TEXT NOT NULL,
  cited_bindings TEXT NOT NULL,
  who TEXT NOT NULL CHECK (who <> ''),
  decided_on TEXT NOT NULL CHECK (decided_on <> ''),
  supersedes TEXT CHECK (supersedes <> ''),
  superseded_by TEXT CHECK (superseded_by <> ''),
  position INTEGER CHECK (position >= 1),
  PRIMARY KEY (decision_id),
  FOREIGN KEY (supersedes) REFERENCES decisions (decision_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (superseded_by) REFERENCES decisions (decision_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  when_missing TEXT NOT NULL DEFAULT 'nothing' CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
) STRICT;
CREATE TABLE IF NOT EXISTS document_scopes (
  document_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  PRIMARY KEY (document_id, scope_id),
  FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS document_sections (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  n INTEGER NOT NULL CHECK (n >= 1),
  heading TEXT NOT NULL CHECK (heading <> ''),
  body TEXT NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n),
  FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS document_tags (
  document_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (document_id, tag_id),
  FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS documents (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  title TEXT NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id),
  FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS example_pairs (
  rule_id TEXT NOT NULL,
  number INTEGER NOT NULL CHECK (number >= 1),
  target TEXT NOT NULL CHECK (target <> ''),
  PRIMARY KEY (rule_id, number),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  n INTEGER NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, n),
  FOREIGN KEY (rule_id, scope_id) REFERENCES exemptions (rule_id, scope_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX IF NOT EXISTS exemption_sources_reference ON exemption_sources (rule_id, scope_id, source_id, location);
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, scope_id),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS lock (
  only_row INTEGER NOT NULL DEFAULT 1 CHECK (only_row = 1),
  format INTEGER NOT NULL CHECK (format >= 1),
  "release" TEXT NOT NULL CHECK ("release" <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  fingerprint TEXT NOT NULL CHECK (fingerprint <> ''),
  "commit" TEXT CHECK ("commit" <> ''),
  PRIMARY KEY (only_row)
) STRICT;
CREATE TABLE IF NOT EXISTS lock_files (
  path TEXT NOT NULL CHECK (path <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
) STRICT;
CREATE TABLE IF NOT EXISTS lock_plugins (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (name)
) STRICT;
CREATE TABLE IF NOT EXISTS lock_tools (
  path TEXT NOT NULL CHECK (path <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
) STRICT;
CREATE TABLE IF NOT EXISTS places (
  place_id TEXT NOT NULL CHECK (place_id <> ''),
  shape TEXT NOT NULL CHECK (shape IN ('paths', 'sets', 'words')),
  line TEXT NOT NULL CHECK (line <> ''),
  example TEXT,
  exempts INTEGER CHECK (exempts IN (0, 1)),
  one INTEGER CHECK (one IN (0, 1)),
  own_groups INTEGER CHECK (own_groups IN (0, 1)),
  PRIMARY KEY (place_id)
) STRICT;
CREATE TABLE IF NOT EXISTS project_holds (
  project TEXT NOT NULL CHECK (project <> ''),
  body TEXT NOT NULL,
  PRIMARY KEY (project)
) STRICT;
CREATE TABLE IF NOT EXISTS row_rulebooks (
  table_name TEXT NOT NULL CHECK (table_name <> ''),
  row_id TEXT NOT NULL CHECK (row_id <> ''),
  rulebook TEXT NOT NULL CHECK (rulebook <> ''),
  content TEXT,
  PRIMARY KEY (table_name, row_id, rulebook)
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rule_aliases (
  alias TEXT NOT NULL,
  rule_id TEXT NOT NULL,
  PRIMARY KEY (alias),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id TEXT NOT NULL,
  definition TEXT CHECK (definition <> ''),
  pros TEXT NOT NULL,
  cons TEXT NOT NULL,
  decision TEXT CHECK (decision <> ''),
  PRIMARY KEY (rule_id),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id TEXT NOT NULL,
  related_rule_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (related_rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, scope_id),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id TEXT NOT NULL,
  n INTEGER NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  backs TEXT NOT NULL CHECK (backs IN ('statement', 'check')),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, n),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX IF NOT EXISTS rule_sources_reference ON rule_sources (rule_id, source_id, backs, location);
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, tag_id),
  FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rulebook (
  only_row INTEGER NOT NULL DEFAULT 1 CHECK (only_row = 1),
  rule_file_dimensions TEXT NOT NULL,
  contract INTEGER NOT NULL CHECK (contract >= 1),
  language TEXT NOT NULL CHECK (language <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('base', 'companion', 'fork', 'archived')),
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  min_engine TEXT CHECK (min_engine <> ''),
  docs_url TEXT CHECK (docs_url <> ''),
  explorer_url TEXT CHECK (explorer_url <> ''),
  docs_profile TEXT CHECK (docs_profile <> ''),
  statement_words INTEGER NOT NULL CHECK (statement_words >= 0),
  reasoning_words INTEGER NOT NULL CHECK (reasoning_words >= 0),
  contribution TEXT NOT NULL CHECK (contribution IN ('open', 'proposals', 'closed')),
  checker_second_reviewer INTEGER NOT NULL CHECK (checker_second_reviewer IN (0, 1)),
  checker_proof TEXT CHECK (checker_proof IN ('isolated', 'sandboxed')),
  decision_required INTEGER NOT NULL CHECK (decision_required IN (0, 1)),
  trial_releases INTEGER NOT NULL CHECK (trial_releases >= 1),
  review_days INTEGER NOT NULL CHECK (review_days >= 1),
  presets_in_tree INTEGER CHECK (presets_in_tree IN (0, 1)),
  private INTEGER CHECK (private IN (0, 1)),
  size_guard_tokens INTEGER CHECK (size_guard_tokens >= 1),
  copy_threshold_rows INTEGER CHECK (copy_threshold_rows >= 1),
  agents_max_file_bytes INTEGER CHECK (agents_max_file_bytes >= 1),
  review_max_file_bytes INTEGER CHECK (review_max_file_bytes >= 1),
  require TEXT,
  lock TEXT,
  licence_rules TEXT NOT NULL CHECK (licence_rules <> ''),
  licence_checker_code TEXT CHECK (licence_checker_code <> ''),
  licence_presets TEXT CHECK (licence_presets <> ''),
  PRIMARY KEY (only_row)
) STRICT;
CREATE TABLE IF NOT EXISTS rulebook_allows (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  project TEXT NOT NULL CHECK (project <> ''),
  reason TEXT NOT NULL CHECK (reason <> ''),
  until_day TEXT NOT NULL CHECK (until_day <> ''),
  owner TEXT CHECK (owner <> ''),
  approved_by TEXT CHECK (approved_by <> ''),
  review_by TEXT CHECK (review_by <> ''),
  PRIMARY KEY (rule_id, project)
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rulebook_base (
  only_row INTEGER NOT NULL DEFAULT 1 CHECK (only_row = 1),
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  source TEXT CHECK (source <> ''),
  fingerprint TEXT CHECK (fingerprint <> ''),
  publishers TEXT NOT NULL,
  PRIMARY KEY (only_row)
) STRICT;
CREATE TABLE IF NOT EXISTS rulebook_base_allows (
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  project TEXT NOT NULL CHECK (project <> ''),
  reason TEXT NOT NULL CHECK (reason <> ''),
  until_day TEXT NOT NULL CHECK (until_day <> ''),
  owner TEXT CHECK (owner <> ''),
  approved_by TEXT CHECK (approved_by <> ''),
  review_by TEXT CHECK (review_by <> ''),
  PRIMARY KEY (other_rulebook, rule_id, project),
  FOREIGN KEY (other_rulebook) REFERENCES rulebook_bases (other_rulebook) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS rulebook_bases (
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  fingerprint TEXT NOT NULL CHECK (fingerprint <> ''),
  lock TEXT,
  require TEXT,
  require_rules TEXT,
  PRIMARY KEY (other_rulebook)
) STRICT;
CREATE TABLE IF NOT EXISTS rulebook_owners (
  owner_id TEXT NOT NULL CHECK (owner_id <> ''),
  checker_publishers INTEGER NOT NULL CHECK (checker_publishers IN (0, 1)),
  PRIMARY KEY (owner_id)
) STRICT;
CREATE TABLE IF NOT EXISTS rules (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  statement TEXT NOT NULL CHECK (statement <> ''),
  strength TEXT NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status TEXT NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin TEXT NOT NULL CHECK (origin IN ('authored', 'imported', 'migrated')),
  replaced_by_rule_id TEXT CHECK (replaced_by_rule_id <> ''),
  review_by TEXT CHECK (review_by <> ''),
  zero_by TEXT CHECK (zero_by <> ''),
  files TEXT,
  from_rulebook TEXT CHECK (from_rulebook <> ''),
  level TEXT CHECK (level IN ('error', 'warn', 'report')),
  PRIMARY KEY (rule_id),
  FOREIGN KEY (replaced_by_rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS saved_queries (
  name TEXT NOT NULL CHECK (name <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  sql TEXT NOT NULL CHECK (sql <> ''),
  PRIMARY KEY (name)
) STRICT;
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  is_excluded INTEGER NOT NULL CHECK (is_excluded IN (0, 1)),
  PRIMARY KEY (scope_id, tag_id),
  FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS scopes (
  scope_id TEXT NOT NULL CHECK (scope_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (scope_id)
) STRICT;
CREATE TABLE IF NOT EXISTS sources (
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('standard', 'guide', 'study', 'incident', 'decision-record', 'vendor-document', 'own-decision')),
  title TEXT NOT NULL CHECK (title <> ''),
  locator TEXT NOT NULL CHECK (locator <> ''),
  attribution TEXT CHECK (attribution <> ''),
  verified TEXT CHECK (verified <> ''),
  PRIMARY KEY (source_id)
) STRICT;
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id INTEGER NOT NULL,
  tag_id TEXT NOT NULL,
  matcher_kind TEXT NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared') AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '') OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))),
  pattern TEXT,
  name TEXT,
  PRIMARY KEY (matcher_id),
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id TEXT NOT NULL,
  related_tag_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation),
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED,
  FOREIGN KEY (related_tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tag_terms (
  tag_id TEXT NOT NULL,
  term TEXT NOT NULL CHECK (term <> ''),
  PRIMARY KEY (tag_id, term),
  FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS tags (
  tag_id TEXT NOT NULL CHECK (tag_id <> ''),
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  position INTEGER CHECK (position >= 1),
  name TEXT CHECK (name <> ''),
  line TEXT CHECK (line <> ''),
  PRIMARY KEY (tag_id),
  FOREIGN KEY (dimension_id) REFERENCES dimensions (dimension_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS terms (
  term_id TEXT NOT NULL CHECK (term_id <> ''),
  definition TEXT NOT NULL CHECK (definition <> ''),
  literal TEXT CHECK (literal <> ''),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
  PRIMARY KEY (term_id)
) STRICT;
CREATE TABLE IF NOT EXISTS tested_adapters (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
) STRICT;
CREATE TABLE IF NOT EXISTS tested_plugins (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
) STRICT;
CREATE TABLE IF NOT EXISTS tested_tools (
  tool_id TEXT NOT NULL CHECK (tool_id <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (tool_id),
  FOREIGN KEY (tool_id) REFERENCES tools (tool_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
CREATE TABLE IF NOT EXISTS tools (
  tool_id TEXT NOT NULL CHECK (tool_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  hand_written_presets INTEGER NOT NULL CHECK (hand_written_presets IN (0, 1)),
  parts TEXT,
  PRIMARY KEY (tool_id)
) STRICT;
