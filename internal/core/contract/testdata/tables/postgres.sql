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
COMMENT ON TABLE decisions IS E'decisions are what was decided, with the reasons. What a decision cites, the sources, the rules and the bindings, are lists of names.';
COMMENT ON COLUMN decisions.decision_id IS E'the decision''s slug, which history, exclusions and rules name';
COMMENT ON COLUMN decisions.title IS E'what it is called';
COMMENT ON COLUMN decisions.text IS E'what was decided and why';
COMMENT ON COLUMN decisions.rejected IS E'the options that were not taken, [] when none';
COMMENT ON COLUMN decisions.cited_sources IS E'the slugs of the sources it rests on, [] when none';
COMMENT ON COLUMN decisions.cited_rules IS E'the ids of the rules it rests on, [] when none';
COMMENT ON COLUMN decisions.cited_bindings IS E'the bindings it rests on, each <rule id> <tool> <key>, [] when none';
COMMENT ON COLUMN decisions.who IS E'who decided it';
COMMENT ON COLUMN decisions.decided_on IS E'the day, YYYY-MM-DD';
COMMENT ON COLUMN decisions.supersedes IS E'the decision this one replaces';
COMMENT ON COLUMN decisions.superseded_by IS E'the decision that replaced this one';
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  when_missing TEXT NOT NULL DEFAULT 'nothing' CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
);
COMMENT ON TABLE dimensions IS E'dimensions are the ways a tag can say what a package or a file is. A name is a row value, never a table or a column.';
COMMENT ON COLUMN dimensions.dimension_id IS E'the dimension''s own name, read from the rulebook';
COMMENT ON COLUMN dimensions.description IS E'what the dimension tells about a package';
COMMENT ON COLUMN dimensions.when_missing IS E'what happens when a package has no tag of it';
CREATE TABLE IF NOT EXISTS document_sections (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  n BIGINT NOT NULL CHECK (n >= 1),
  heading TEXT NOT NULL CHECK (heading <> ''),
  body TEXT NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n)
);
COMMENT ON TABLE document_sections IS E'document_sections hold a document''s long text, one row for each section in the order it is read.';
COMMENT ON COLUMN document_sections.document_id IS E'the document';
COMMENT ON COLUMN document_sections.n IS E'the section''s position, from 1';
COMMENT ON COLUMN document_sections.heading IS E'its heading';
COMMENT ON COLUMN document_sections.body IS E'its text';
CREATE TABLE IF NOT EXISTS documents (
  document_id TEXT NOT NULL CHECK (document_id <> ''),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  title TEXT NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id)
);
COMMENT ON TABLE documents IS E'documents are the guides a rulebook carries, each one a source. The text of a document is in its sections, which are a table of their own.';
COMMENT ON COLUMN documents.document_id IS E'the document''s slug';
COMMENT ON COLUMN documents.source_id IS E'the source the document is';
COMMENT ON COLUMN documents.title IS E'what it is called';
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, n)
);
COMMENT ON TABLE exemption_sources IS E'exemption_sources are what backs an exemption''s reason, in the shape of rule_sources without backs.';
COMMENT ON COLUMN exemption_sources.rule_id IS E'the exempted rule';
COMMENT ON COLUMN exemption_sources.scope_id IS E'the scope';
COMMENT ON COLUMN exemption_sources.n IS E'the position in the line''s sources list, from 1';
COMMENT ON COLUMN exemption_sources.source_id IS E'the source that backs it';
COMMENT ON COLUMN exemption_sources.location IS E'where in the source, when it says';
COMMENT ON COLUMN exemption_sources.says IS E'what the source says there, when quoted';
CREATE UNIQUE INDEX IF NOT EXISTS exemption_sources_reference ON exemption_sources (rule_id, scope_id, source_id, location);
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  reason TEXT NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, scope_id)
);
COMMENT ON TABLE exemptions IS E'exemptions say a scope is exempt from a rule, and why.';
COMMENT ON COLUMN exemptions.rule_id IS E'the rule';
COMMENT ON COLUMN exemptions.scope_id IS E'the scope it does not apply in';
COMMENT ON COLUMN exemptions.reason IS E'why';
CREATE TABLE IF NOT EXISTS lock (
  only_row BIGINT NOT NULL DEFAULT 1 CHECK (only_row = 1),
  format BIGINT NOT NULL CHECK (format >= 1),
  release TEXT NOT NULL CHECK (release <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  fingerprint TEXT NOT NULL CHECK (fingerprint <> ''),
  commit TEXT CHECK (commit <> ''),
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE lock IS E'lock is the one row that says which release the project resolved to.';
COMMENT ON COLUMN lock.only_row IS E'1: there is one row';
COMMENT ON COLUMN lock.format IS E'the number of the lock''s form, from 1';
COMMENT ON COLUMN lock.release IS E'the rulebook''s short name';
COMMENT ON COLUMN lock.version IS E'the release, a semantic version with no v';
COMMENT ON COLUMN lock.fingerprint IS E'the content hash of the release''s tree, as the pin holds it';
COMMENT ON COLUMN lock.commit IS E'the commit the release''s tag names, null for a release read from a folder';
CREATE TABLE IF NOT EXISTS lock_files (
  path TEXT NOT NULL CHECK (path <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
COMMENT ON TABLE lock_files IS E'the digest of each rule file of the release, by path';
COMMENT ON COLUMN lock_files.path IS E'the file''s slash-separated path';
COMMENT ON COLUMN lock_files.digest IS E'the file''s digest';
CREATE TABLE IF NOT EXISTS lock_plugins (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE lock_plugins IS E'lock_plugins are the plugin entries the release resolved, by name.';
COMMENT ON COLUMN lock_plugins.name IS E'the plugin''s name';
COMMENT ON COLUMN lock_plugins.version IS E'the plugin''s version, a semantic version with no v';
COMMENT ON COLUMN lock_plugins.digest IS E'the digest of the plugin''s module';
CREATE TABLE IF NOT EXISTS lock_tools (
  path TEXT NOT NULL CHECK (path <> ''),
  digest TEXT NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
COMMENT ON TABLE lock_tools IS E'the digest of each tool file installed for the release, by path';
COMMENT ON COLUMN lock_tools.path IS E'the file''s slash-separated path';
COMMENT ON COLUMN lock_tools.digest IS E'the file''s digest';
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id TEXT NOT NULL,
  definition TEXT NOT NULL CHECK (definition <> ''),
  pros TEXT NOT NULL,
  cons TEXT NOT NULL,
  decision TEXT CHECK (decision <> ''),
  PRIMARY KEY (rule_id)
);
COMMENT ON TABLE rule_reasoning IS E'rule_reasoning is why a rule is as it is: one row a rule.';
COMMENT ON COLUMN rule_reasoning.rule_id IS E'the rule';
COMMENT ON COLUMN rule_reasoning.definition IS E'what the rule means';
COMMENT ON COLUMN rule_reasoning.pros IS E'what is for it, [] when none';
COMMENT ON COLUMN rule_reasoning.cons IS E'what is against it, [] when none';
COMMENT ON COLUMN rule_reasoning.decision IS E'the decision that settled it, when one did';
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id TEXT NOT NULL,
  related_rule_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation)
);
COMMENT ON TABLE rule_relations IS E'rule_relations say how a rule relates to another.';
COMMENT ON COLUMN rule_relations.rule_id IS E'the rule';
COMMENT ON COLUMN rule_relations.related_rule_id IS E'the rule it relates to';
COMMENT ON COLUMN rule_relations.relation IS E'how';
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, scope_id)
);
COMMENT ON TABLE rule_scopes IS E'the scopes a rule applies in';
COMMENT ON COLUMN rule_scopes.rule_id IS E'the thing that has the other';
COMMENT ON COLUMN rule_scopes.scope_id IS E'the thing it has';
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  backs TEXT NOT NULL CHECK (backs IN ('statement', 'check')),
  location TEXT CHECK (location <> ''),
  says TEXT CHECK (says <> ''),
  PRIMARY KEY (rule_id, n)
);
COMMENT ON TABLE rule_sources IS E'rule_sources are what backs a rule: its statement or its check.';
COMMENT ON COLUMN rule_sources.rule_id IS E'the rule';
COMMENT ON COLUMN rule_sources.n IS E'the position in the line''s sources list, from 1';
COMMENT ON COLUMN rule_sources.source_id IS E'the source that backs it';
COMMENT ON COLUMN rule_sources.backs IS E'what it backs: the statement, or the check';
COMMENT ON COLUMN rule_sources.location IS E'where in the source, when it says';
COMMENT ON COLUMN rule_sources.says IS E'what the source says there, when quoted';
CREATE UNIQUE INDEX IF NOT EXISTS rule_sources_reference ON rule_sources (rule_id, source_id, backs, location);
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (rule_id, tag_id)
);
COMMENT ON TABLE rule_tags IS E'the tags a rule is filed under';
COMMENT ON COLUMN rule_tags.rule_id IS E'the thing that has the other';
COMMENT ON COLUMN rule_tags.tag_id IS E'the thing it has';
CREATE TABLE IF NOT EXISTS rulebook (
  only_row BIGINT NOT NULL DEFAULT 1 CHECK (only_row = 1),
  rule_file_dimensions TEXT NOT NULL,
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE rulebook IS E'rulebook is the one row that says how the rulebook is laid out in files.';
COMMENT ON COLUMN rulebook.only_row IS E'1: there is one row';
COMMENT ON COLUMN rulebook.rule_file_dimensions IS E'the dimensions whose tag names a rule''s folder and file, in order';
CREATE TABLE IF NOT EXISTS rules (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  statement TEXT NOT NULL CHECK (statement <> ''),
  strength TEXT NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status TEXT NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin TEXT NOT NULL CHECK (origin IN ('authored', 'migrated')),
  replaced_by_rule_id TEXT CHECK (replaced_by_rule_id <> ''),
  PRIMARY KEY (rule_id)
);
COMMENT ON TABLE rules IS E'rules are the rules themselves, the short fields. The reasoning, the links and the sources are tables of their own.';
COMMENT ON COLUMN rules.rule_id IS E'the rule''s own name';
COMMENT ON COLUMN rules.statement IS E'what the rule says';
COMMENT ON COLUMN rules.strength IS E'how binding the rule is';
COMMENT ON COLUMN rules.status IS E'where it is in its life';
COMMENT ON COLUMN rules.origin IS E'written for this rulebook, or carried from an older one';
COMMENT ON COLUMN rules.replaced_by_rule_id IS E'the rule that replaces this one, when it is retired';
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  is_excluded BIGINT NOT NULL CHECK (is_excluded IN (0, 1)),
  PRIMARY KEY (scope_id, tag_id)
);
COMMENT ON TABLE scope_tags IS E'scope_tags are the tags a scope requires or excludes.';
COMMENT ON COLUMN scope_tags.scope_id IS E'the scope';
COMMENT ON COLUMN scope_tags.tag_id IS E'the tag';
COMMENT ON COLUMN scope_tags.is_excluded IS E'true: the scope holds only where the tag is absent';
CREATE TABLE IF NOT EXISTS scopes (
  scope_id TEXT NOT NULL CHECK (scope_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (scope_id)
);
COMMENT ON TABLE scopes IS E'scopes are the places a rule applies: a set of tags a package or a file must hold, or must not.';
COMMENT ON COLUMN scopes.scope_id IS E'the scope''s own name, assigned in the rulebook';
COMMENT ON COLUMN scopes.description IS E'where it applies';
CREATE TABLE IF NOT EXISTS sources (
  source_id TEXT NOT NULL CHECK (source_id <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('standard', 'guide', 'study', 'incident', 'decision-record', 'vendor-document', 'own-decision')),
  title TEXT NOT NULL CHECK (title <> ''),
  locator TEXT NOT NULL CHECK (locator <> ''),
  attribution TEXT CHECK (attribution <> ''),
  verified TEXT CHECK (verified <> ''),
  PRIMARY KEY (source_id)
);
COMMENT ON TABLE sources IS E'sources are the things the rules cite: a standard, a guide, a study, an incident, a decision record, a vendor''s document or an own decision.';
COMMENT ON COLUMN sources.source_id IS E'the source''s slug, which a citation names';
COMMENT ON COLUMN sources.kind IS E'what it is';
COMMENT ON COLUMN sources.title IS E'what it is called';
COMMENT ON COLUMN sources.locator IS E'where it is: a URL, an ISBN, a DOI, an RFC or a decision slug';
COMMENT ON COLUMN sources.attribution IS E'who wrote it, when credited';
COMMENT ON COLUMN sources.verified IS E'the day someone opened it, YYYY-MM-DD';
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id BIGINT GENERATED ALWAYS AS IDENTITY NOT NULL,
  tag_id TEXT NOT NULL,
  matcher_kind TEXT NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared') AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '') OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))),
  pattern TEXT,
  name TEXT,
  PRIMARY KEY (matcher_id)
);
COMMENT ON TABLE tag_matchers IS E'tag_matchers say how a tag is given to a file or a package.';
COMMENT ON COLUMN tag_matchers.matcher_id IS E'the database numbers a matcher';
COMMENT ON COLUMN tag_matchers.tag_id IS E'the tag the matcher gives';
COMMENT ON COLUMN tag_matchers.matcher_kind IS E'how: a path, a file present, a dependency or a declaration';
COMMENT ON COLUMN tag_matchers.pattern IS E'the glob, for a path or a file';
COMMENT ON COLUMN tag_matchers.name IS E'the dependency or the declared name';
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id TEXT NOT NULL,
  related_tag_id TEXT NOT NULL,
  relation TEXT NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation)
);
COMMENT ON TABLE tag_relations IS E'tag_relations say what a tag implies: a tag that implies another holds it too.';
COMMENT ON COLUMN tag_relations.tag_id IS E'the tag that implies';
COMMENT ON COLUMN tag_relations.related_tag_id IS E'the tag it implies';
COMMENT ON COLUMN tag_relations.relation IS E'the one relation there is';
CREATE TABLE IF NOT EXISTS tag_terms (
  tag_id TEXT NOT NULL,
  term TEXT NOT NULL CHECK (term <> ''),
  PRIMARY KEY (tag_id, term)
);
COMMENT ON TABLE tag_terms IS E'tag_terms are the words a search for a tag also matches: free text, one row a word.';
COMMENT ON COLUMN tag_terms.tag_id IS E'the tag the word finds';
COMMENT ON COLUMN tag_terms.term IS E'the word';
CREATE TABLE IF NOT EXISTS tags (
  tag_id TEXT NOT NULL CHECK (tag_id <> ''),
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  PRIMARY KEY (tag_id)
);
COMMENT ON TABLE tags IS E'tags are the values of a dimension a package or a file can hold.';
COMMENT ON COLUMN tags.tag_id IS E'the tag''s own name';
COMMENT ON COLUMN tags.dimension_id IS E'the dimension the tag is a value of';
COMMENT ON COLUMN tags.description IS E'what holding the tag says';
CREATE TABLE IF NOT EXISTS terms (
  term_id TEXT NOT NULL CHECK (term_id <> ''),
  definition TEXT NOT NULL CHECK (definition <> ''),
  literal TEXT CHECK (literal <> ''),
  status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'retired')),
  PRIMARY KEY (term_id)
);
COMMENT ON TABLE terms IS E'terms are the words a rulebook defines once.';
COMMENT ON COLUMN terms.term_id IS E'the term''s slug';
COMMENT ON COLUMN terms.definition IS E'what the word means';
COMMENT ON COLUMN terms.literal IS E'the header name, package or other literal it stands for';
COMMENT ON COLUMN terms.status IS E'a retired term stays in the file and no statement may use it';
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
