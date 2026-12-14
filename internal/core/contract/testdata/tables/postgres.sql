CREATE TABLE IF NOT EXISTS binding_options (
  rule_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  name TEXT NOT NULL CHECK (name <> ''),
  value_type TEXT NOT NULL CHECK (value_type IN ('string', 'number', 'boolean', 'list', 'object')),
  is_required BIGINT NOT NULL CHECK (is_required IN (0, 1)),
  config_key TEXT NOT NULL CHECK (config_key <> ''),
  stricter TEXT NOT NULL CHECK (stricter IN ('higher', 'lower', 'on', 'off', 'none')),
  PRIMARY KEY (rule_id, n, name)
);
CREATE TABLE IF NOT EXISTS bindings (
  rule_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  tool_id TEXT NOT NULL,
  target TEXT NOT NULL CHECK (target <> ''),
  entry TEXT NOT NULL CHECK (entry <> ''),
  entry_value TEXT,
  options TEXT,
  severity TEXT NOT NULL CHECK (severity IN ('error', 'warning', 'info', 'off')),
  reason TEXT CHECK (reason <> '' AND severity = 'off'),
  rung BIGINT NOT NULL CHECK (rung >= 0 AND rung <= 6),
  run_point TEXT NOT NULL CHECK (run_point IN ('edit', 'commit', 'push', 'land', 'review', 'release', 'deploy')),
  remedy TEXT CHECK (remedy <> ''),
  pair BIGINT CHECK (pair >= 1),
  pair_path TEXT CHECK (pair_path <> ''),
  tightens TEXT CHECK (tightens <> ''),
  checker TEXT CHECK (checker <> ''),
  PRIMARY KEY (rule_id, n)
);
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
  PRIMARY KEY (decision_id)
);
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  when_missing TEXT NOT NULL DEFAULT 'nothing' CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
);
CREATE TABLE IF NOT EXISTS document_sections (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  n BIGINT NOT NULL CHECK (n >= 1),
  heading TEXT NOT NULL CHECK (heading <> ''),
  body TEXT NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n)
);
CREATE TABLE IF NOT EXISTS documents (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  title TEXT NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id)
);
CREATE TABLE IF NOT EXISTS example_pairs (
  rule_id TEXT NOT NULL,
  number BIGINT NOT NULL CHECK (number >= 1),
  target TEXT NOT NULL CHECK (target <> ''),
  PRIMARY KEY (rule_id, number)
);
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, n)
);
CREATE UNIQUE INDEX IF NOT EXISTS exemption_sources_reference ON exemption_sources (rule_id, scope_id, source_id, location);
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, scope_id)
);
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id TEXT NOT NULL,
  definition TEXT NOT NULL CHECK (definition <> ''),
  pros TEXT NOT NULL,
  cons TEXT NOT NULL,
  decision TEXT CHECK (decision <> ''),
  PRIMARY KEY (rule_id)
);
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id TEXT NOT NULL,
  related_rule_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation)
);
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, scope_id)
);
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  backs TEXT NOT NULL CHECK (backs IN ('statement', 'check')),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, n)
);
CREATE UNIQUE INDEX IF NOT EXISTS rule_sources_reference ON rule_sources (rule_id, source_id, backs, location);
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, tag_id)
);
CREATE TABLE IF NOT EXISTS rulebook (
  only_row BIGINT NOT NULL DEFAULT 1 CHECK (only_row = 1),
  rule_file_dimensions TEXT NOT NULL,
  PRIMARY KEY (only_row)
);
CREATE TABLE IF NOT EXISTS rules (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  statement TEXT NOT NULL CHECK (statement <> ''),
  strength TEXT NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status TEXT NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin TEXT NOT NULL CHECK (origin IN ('authored', 'migrated')),
  replaced_by_rule_id TEXT CHECK (replaced_by_rule_id <> ''),
  PRIMARY KEY (rule_id)
);
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  is_excluded BIGINT NOT NULL CHECK (is_excluded IN (0, 1)),
  PRIMARY KEY (scope_id, tag_id)
);
CREATE TABLE IF NOT EXISTS scopes (
  scope_id TEXT NOT NULL CHECK (scope_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (scope_id)
);
CREATE TABLE IF NOT EXISTS sources (
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('standard', 'guide', 'study', 'incident', 'decision-record', 'vendor-document', 'own-decision')),
  title TEXT NOT NULL CHECK (title <> ''),
  locator TEXT NOT NULL CHECK (locator <> ''),
  attribution TEXT CHECK (attribution <> ''),
  verified TEXT CHECK (verified <> ''),
  PRIMARY KEY (source_id)
);
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id BIGINT GENERATED ALWAYS AS IDENTITY NOT NULL,
  tag_id TEXT NOT NULL,
  matcher_kind TEXT NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared') AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '') OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))),
  pattern TEXT,
  name TEXT,
  PRIMARY KEY (matcher_id)
);
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id TEXT NOT NULL,
  related_tag_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation)
);
CREATE TABLE IF NOT EXISTS tag_terms (
  tag_id TEXT NOT NULL,
  term TEXT NOT NULL CHECK (term <> ''),
  PRIMARY KEY (tag_id, term)
);
CREATE TABLE IF NOT EXISTS tags (
  tag_id TEXT NOT NULL CHECK (tag_id <> ''),
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (tag_id)
);
CREATE TABLE IF NOT EXISTS terms (
  term_id TEXT NOT NULL CHECK (term_id <> ''),
  definition TEXT NOT NULL CHECK (definition <> ''),
  literal TEXT CHECK (literal <> ''),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
  PRIMARY KEY (term_id)
);
CREATE TABLE IF NOT EXISTS tools (
  tool_id TEXT NOT NULL CHECK (tool_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (tool_id)
);
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'binding_options_rule_id_n_fkey' AND conrelid = 'binding_options'::regclass) THEN
    ALTER TABLE binding_options ADD CONSTRAINT binding_options_rule_id_n_fkey FOREIGN KEY (rule_id, n) REFERENCES bindings (rule_id, n) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'bindings_rule_id_fkey' AND conrelid = 'bindings'::regclass) THEN
    ALTER TABLE bindings ADD CONSTRAINT bindings_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'bindings_tool_id_fkey' AND conrelid = 'bindings'::regclass) THEN
    ALTER TABLE bindings ADD CONSTRAINT bindings_tool_id_fkey FOREIGN KEY (tool_id) REFERENCES tools (tool_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'bindings_rule_id_pair_fkey' AND conrelid = 'bindings'::regclass) THEN
    ALTER TABLE bindings ADD CONSTRAINT bindings_rule_id_pair_fkey FOREIGN KEY (rule_id, pair) REFERENCES example_pairs (rule_id, number) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'decisions_supersedes_fkey' AND conrelid = 'decisions'::regclass) THEN
    ALTER TABLE decisions ADD CONSTRAINT decisions_supersedes_fkey FOREIGN KEY (supersedes) REFERENCES decisions (decision_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'decisions_superseded_by_fkey' AND conrelid = 'decisions'::regclass) THEN
    ALTER TABLE decisions ADD CONSTRAINT decisions_superseded_by_fkey FOREIGN KEY (superseded_by) REFERENCES decisions (decision_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_sections_document_id_fkey' AND conrelid = 'document_sections'::regclass) THEN
    ALTER TABLE document_sections ADD CONSTRAINT document_sections_document_id_fkey FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'documents_source_id_fkey' AND conrelid = 'documents'::regclass) THEN
    ALTER TABLE documents ADD CONSTRAINT documents_source_id_fkey FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'example_pairs_rule_id_fkey' AND conrelid = 'example_pairs'::regclass) THEN
    ALTER TABLE example_pairs ADD CONSTRAINT example_pairs_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'exemption_sources_rule_id_scope_id_fkey' AND conrelid = 'exemption_sources'::regclass) THEN
    ALTER TABLE exemption_sources ADD CONSTRAINT exemption_sources_rule_id_scope_id_fkey FOREIGN KEY (rule_id, scope_id) REFERENCES exemptions (rule_id, scope_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'exemption_sources_source_id_fkey' AND conrelid = 'exemption_sources'::regclass) THEN
    ALTER TABLE exemption_sources ADD CONSTRAINT exemption_sources_source_id_fkey FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'exemptions_rule_id_fkey' AND conrelid = 'exemptions'::regclass) THEN
    ALTER TABLE exemptions ADD CONSTRAINT exemptions_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'exemptions_scope_id_fkey' AND conrelid = 'exemptions'::regclass) THEN
    ALTER TABLE exemptions ADD CONSTRAINT exemptions_scope_id_fkey FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_reasoning_rule_id_fkey' AND conrelid = 'rule_reasoning'::regclass) THEN
    ALTER TABLE rule_reasoning ADD CONSTRAINT rule_reasoning_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_relations_rule_id_fkey' AND conrelid = 'rule_relations'::regclass) THEN
    ALTER TABLE rule_relations ADD CONSTRAINT rule_relations_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_relations_related_rule_id_fkey' AND conrelid = 'rule_relations'::regclass) THEN
    ALTER TABLE rule_relations ADD CONSTRAINT rule_relations_related_rule_id_fkey FOREIGN KEY (related_rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_scopes_rule_id_fkey' AND conrelid = 'rule_scopes'::regclass) THEN
    ALTER TABLE rule_scopes ADD CONSTRAINT rule_scopes_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_scopes_scope_id_fkey' AND conrelid = 'rule_scopes'::regclass) THEN
    ALTER TABLE rule_scopes ADD CONSTRAINT rule_scopes_scope_id_fkey FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_sources_rule_id_fkey' AND conrelid = 'rule_sources'::regclass) THEN
    ALTER TABLE rule_sources ADD CONSTRAINT rule_sources_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_sources_source_id_fkey' AND conrelid = 'rule_sources'::regclass) THEN
    ALTER TABLE rule_sources ADD CONSTRAINT rule_sources_source_id_fkey FOREIGN KEY (source_id) REFERENCES sources (source_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_tags_rule_id_fkey' AND conrelid = 'rule_tags'::regclass) THEN
    ALTER TABLE rule_tags ADD CONSTRAINT rule_tags_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_tags_tag_id_fkey' AND conrelid = 'rule_tags'::regclass) THEN
    ALTER TABLE rule_tags ADD CONSTRAINT rule_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rules_replaced_by_rule_id_fkey' AND conrelid = 'rules'::regclass) THEN
    ALTER TABLE rules ADD CONSTRAINT rules_replaced_by_rule_id_fkey FOREIGN KEY (replaced_by_rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'scope_tags_scope_id_fkey' AND conrelid = 'scope_tags'::regclass) THEN
    ALTER TABLE scope_tags ADD CONSTRAINT scope_tags_scope_id_fkey FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'scope_tags_tag_id_fkey' AND conrelid = 'scope_tags'::regclass) THEN
    ALTER TABLE scope_tags ADD CONSTRAINT scope_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tag_matchers_tag_id_fkey' AND conrelid = 'tag_matchers'::regclass) THEN
    ALTER TABLE tag_matchers ADD CONSTRAINT tag_matchers_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tag_relations_tag_id_fkey' AND conrelid = 'tag_relations'::regclass) THEN
    ALTER TABLE tag_relations ADD CONSTRAINT tag_relations_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tag_relations_related_tag_id_fkey' AND conrelid = 'tag_relations'::regclass) THEN
    ALTER TABLE tag_relations ADD CONSTRAINT tag_relations_related_tag_id_fkey FOREIGN KEY (related_tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tag_terms_tag_id_fkey' AND conrelid = 'tag_terms'::regclass) THEN
    ALTER TABLE tag_terms ADD CONSTRAINT tag_terms_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tags_dimension_id_fkey' AND conrelid = 'tags'::regclass) THEN
    ALTER TABLE tags ADD CONSTRAINT tags_dimension_id_fkey FOREIGN KEY (dimension_id) REFERENCES dimensions (dimension_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
