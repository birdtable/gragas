CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id VARCHAR NOT NULL CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  when_missing VARCHAR DEFAULT 'nothing' NOT NULL CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
);
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, n)
);
CREATE UNIQUE INDEX IF NOT EXISTS exemption_sources_reference ON exemption_sources (rule_id, scope_id, source_id, location);
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, scope_id)
);
CREATE TABLE IF NOT EXISTS lock (
  only_row BIGINT DEFAULT 1 NOT NULL CHECK (only_row = 1),
  format BIGINT NOT NULL CHECK (format >= 1),
  release VARCHAR NOT NULL CHECK (release <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  fingerprint VARCHAR NOT NULL CHECK (fingerprint <> ''),
  commit VARCHAR CHECK (commit <> ''),
  PRIMARY KEY (only_row)
);
CREATE TABLE IF NOT EXISTS lock_accepted (
  entry BIGINT NOT NULL CHECK (entry >= 1),
  who VARCHAR NOT NULL CHECK (who <> ''),
  day VARCHAR NOT NULL CHECK (day <> ''),
  plan VARCHAR NOT NULL CHECK (plan <> ''),
  command VARCHAR NOT NULL CHECK (command <> ''),
  PRIMARY KEY (entry)
);
CREATE TABLE IF NOT EXISTS lock_files (
  path VARCHAR NOT NULL CHECK (path <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
CREATE TABLE IF NOT EXISTS lock_plugins (
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (name)
);
CREATE TABLE IF NOT EXISTS lock_tools (
  path VARCHAR NOT NULL CHECK (path <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id VARCHAR NOT NULL,
  definition VARCHAR NOT NULL CHECK (definition <> ''),
  pros VARCHAR[] NOT NULL,
  cons VARCHAR[] NOT NULL,
  decision VARCHAR CHECK (decision <> ''),
  PRIMARY KEY (rule_id)
);
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id VARCHAR NOT NULL,
  related_rule_id VARCHAR NOT NULL,
  relation VARCHAR NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation)
);
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  PRIMARY KEY (rule_id, scope_id)
);
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id VARCHAR NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  backs VARCHAR NOT NULL CHECK (backs IN ('statement', 'check')),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, n)
);
CREATE UNIQUE INDEX IF NOT EXISTS rule_sources_reference ON rule_sources (rule_id, source_id, backs, location);
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  PRIMARY KEY (rule_id, tag_id)
);
CREATE TABLE IF NOT EXISTS rulebook (
  only_row BIGINT DEFAULT 1 NOT NULL CHECK (only_row = 1),
  rule_file_dimensions VARCHAR[] NOT NULL,
  PRIMARY KEY (only_row)
);
CREATE TABLE IF NOT EXISTS rules (
  rule_id VARCHAR NOT NULL CHECK (rule_id <> ''),
  statement VARCHAR NOT NULL CHECK (statement <> ''),
  strength VARCHAR NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status VARCHAR NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin VARCHAR NOT NULL CHECK (origin IN ('authored', 'migrated')),
  replaced_by_rule_id VARCHAR CHECK (replaced_by_rule_id <> ''),
  PRIMARY KEY (rule_id)
);
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  is_excluded BOOLEAN NOT NULL,
  PRIMARY KEY (scope_id, tag_id)
);
CREATE TABLE IF NOT EXISTS scopes (
  scope_id VARCHAR NOT NULL CHECK (scope_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  PRIMARY KEY (scope_id)
);
CREATE SEQUENCE IF NOT EXISTS tag_matchers_matcher_id_seq;
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id BIGINT DEFAULT nextval('tag_matchers_matcher_id_seq') NOT NULL,
  tag_id VARCHAR NOT NULL,
  matcher_kind VARCHAR NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared') AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '') OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))),
  pattern VARCHAR,
  name VARCHAR,
  PRIMARY KEY (matcher_id)
);
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id VARCHAR NOT NULL,
  related_tag_id VARCHAR NOT NULL,
  relation VARCHAR NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation)
);
CREATE TABLE IF NOT EXISTS tag_terms (
  tag_id VARCHAR NOT NULL,
  term VARCHAR NOT NULL CHECK (term <> ''),
  PRIMARY KEY (tag_id, term)
);
CREATE TABLE IF NOT EXISTS tags (
  tag_id VARCHAR NOT NULL CHECK (tag_id <> ''),
  dimension_id VARCHAR NOT NULL CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  PRIMARY KEY (tag_id)
);
