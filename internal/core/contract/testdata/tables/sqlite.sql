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
CREATE TABLE IF NOT EXISTS document_sections (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  n INTEGER NOT NULL CHECK (n >= 1),
  heading TEXT NOT NULL CHECK (heading <> ''),
  body TEXT NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n),
  FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED
) STRICT, WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS documents (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  title TEXT NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id),
  FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED
) STRICT;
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
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id TEXT NOT NULL,
  definition TEXT NOT NULL CHECK (definition <> ''),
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
  PRIMARY KEY (only_row)
) STRICT;
CREATE TABLE IF NOT EXISTS rules (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  statement TEXT NOT NULL CHECK (statement <> ''),
  strength TEXT NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status TEXT NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin TEXT NOT NULL CHECK (origin IN ('authored', 'migrated')),
  replaced_by_rule_id TEXT CHECK (replaced_by_rule_id <> ''),
  PRIMARY KEY (rule_id),
  FOREIGN KEY (replaced_by_rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED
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
