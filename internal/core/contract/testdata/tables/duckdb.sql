CREATE TABLE IF NOT EXISTS decisions (
  decision_id VARCHAR NOT NULL CHECK (decision_id <> ''),
  title VARCHAR NOT NULL CHECK (title <> ''),
  text VARCHAR NOT NULL CHECK (text <> ''),
  rejected VARCHAR[] NOT NULL,
  cited_sources VARCHAR[] NOT NULL,
  cited_rules VARCHAR[] NOT NULL,
  cited_bindings VARCHAR[] NOT NULL,
  who VARCHAR NOT NULL CHECK (who <> ''),
  decided_on VARCHAR NOT NULL CHECK (decided_on <> ''),
  supersedes VARCHAR CHECK (supersedes <> ''),
  superseded_by VARCHAR CHECK (superseded_by <> ''),
  PRIMARY KEY (decision_id)
);
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id VARCHAR NOT NULL CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  when_missing VARCHAR DEFAULT 'nothing' NOT NULL CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
);
CREATE TABLE IF NOT EXISTS document_scopes (
  document_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  PRIMARY KEY (document_id, scope_id)
);
CREATE TABLE IF NOT EXISTS document_sections (
  document_id VARCHAR NOT NULL CHECK (document_id <> ''),
  n BIGINT NOT NULL CHECK (n >= 1),
  heading VARCHAR NOT NULL CHECK (heading <> ''),
  body VARCHAR NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n)
);
CREATE TABLE IF NOT EXISTS document_tags (
  document_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  PRIMARY KEY (document_id, tag_id)
);
CREATE TABLE IF NOT EXISTS documents (
  document_id VARCHAR NOT NULL CHECK (document_id <> ''),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  title VARCHAR NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id)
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
CREATE TABLE IF NOT EXISTS sources (
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  kind VARCHAR NOT NULL CHECK (kind IN ('standard', 'guide', 'study', 'incident', 'decision-record', 'vendor-document', 'own-decision')),
  title VARCHAR NOT NULL CHECK (title <> ''),
  locator VARCHAR NOT NULL CHECK (locator <> ''),
  attribution VARCHAR CHECK (attribution <> ''),
  verified VARCHAR CHECK (verified <> ''),
  PRIMARY KEY (source_id)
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
CREATE TABLE IF NOT EXISTS terms (
  term_id VARCHAR NOT NULL CHECK (term_id <> ''),
  definition VARCHAR NOT NULL CHECK (definition <> ''),
  literal VARCHAR CHECK (literal <> ''),
  status VARCHAR DEFAULT 'active' NOT NULL CHECK (status IN ('active', 'retired')),
  PRIMARY KEY (term_id)
);
