CREATE TABLE IF NOT EXISTS bindings (
  rule_id VARCHAR NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  tool_id VARCHAR NOT NULL,
  target VARCHAR NOT NULL CHECK (target <> ''),
  entry VARCHAR NOT NULL CHECK (entry <> ''),
  entry_value JSON,
  options JSON,
  severity VARCHAR NOT NULL CHECK (severity IN ('error', 'warning', 'info', 'off')),
  reason VARCHAR CHECK (reason IS NULL OR (reason <> '' AND severity = 'off')),
  misses VARCHAR CHECK (misses IS NULL OR (misses <> '' AND severity <> 'off')),
  no_tool VARCHAR CHECK (no_tool IS NULL OR no_tool <> ''),
  fills JSON,
  shown_by JSON,
  rung BIGINT NOT NULL CHECK (rung >= 0 AND rung <= 6),
  run_point VARCHAR NOT NULL CHECK (run_point IN ('edit', 'commit', 'push', 'land', 'review', 'release', 'deploy')),
  remedy VARCHAR CHECK (remedy <> ''),
  pair BIGINT CHECK (pair >= 1),
  pair_path VARCHAR CHECK (pair_path <> ''),
  tightens VARCHAR CHECK (tightens <> ''),
  checker VARCHAR CHECK (checker <> ''),
  owner JSON,
  PRIMARY KEY (rule_id, n)
);
COMMENT ON TABLE bindings IS 'bindings are the checks that hold a rule, one per tool entry. A binding''s entry and its value are named entry and entry_value, since key and value are reserved words. The rule''s line carries no position for a binding, so n is derived at load from its place in the list, as a source''s is.';
COMMENT ON COLUMN bindings.rule_id IS 'the rule the binding holds';
COMMENT ON COLUMN bindings.n IS 'the binding''s position in the rule''s list, from 1';
COMMENT ON COLUMN bindings.tool_id IS 'the tool that checks';
COMMENT ON COLUMN bindings.target IS 'the target type the tool is run on';
COMMENT ON COLUMN bindings.entry IS 'the tool''s entry; at rung 6 the review question';
COMMENT ON COLUMN bindings.entry_value IS 'the entry''s value, any value, as JSON';
COMMENT ON COLUMN bindings.options IS 'the entry''s options, a mapping, as JSON';
COMMENT ON COLUMN bindings.severity IS 'error, warning, info or off';
COMMENT ON COLUMN bindings.reason IS 'why the entry is off';
COMMENT ON COLUMN bindings.misses IS 'what of the rule the entry does not check, and empty where it holds the whole rule';
COMMENT ON COLUMN bindings.no_tool IS 'why no tool can judge the rule, on a review binding, and empty where a tool may come to check it';
COMMENT ON COLUMN bindings.fills IS 'the options a project''s places fill, as JSON: the place''s id by the option''s path';
COMMENT ON COLUMN bindings.shown_by IS 'what shows that a project has what a waiting binding is about, as JSON: a list of path patterns and dependency names';
COMMENT ON COLUMN bindings.rung IS '0 an upstream preset to 6 a review';
COMMENT ON COLUMN bindings.run_point IS 'when it runs';
COMMENT ON COLUMN bindings.remedy IS 'the tool''s fixer, named and never run';
COMMENT ON COLUMN bindings.pair IS 'the number of the pair that proves the binding';
COMMENT ON COLUMN bindings.pair_path IS 'the path the pair stands at in the fixture it runs in';
COMMENT ON COLUMN bindings.tightens IS 'the rule of a parent or an import this binding tightens';
COMMENT ON COLUMN bindings.checker IS 'the checker-code declaration the entry comes from';
COMMENT ON COLUMN bindings.owner IS 'what, place and per of the one place the rule gives the ban''s subject to, as JSON';
CREATE UNIQUE INDEX IF NOT EXISTS bindings_entry ON bindings (rule_id, tool_id, target, entry);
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
  position BIGINT CHECK (position >= 1),
  PRIMARY KEY (decision_id)
);
COMMENT ON TABLE decisions IS 'decisions are what was decided, with the reasons. What a decision cites, the sources, the rules and the bindings, are lists of names.';
COMMENT ON COLUMN decisions.decision_id IS 'the decision''s slug, which history and rules name';
COMMENT ON COLUMN decisions.title IS 'what it is called';
COMMENT ON COLUMN decisions.text IS 'what was decided and why';
COMMENT ON COLUMN decisions.rejected IS 'the options that were not taken, [] when none';
COMMENT ON COLUMN decisions.cited_sources IS 'the slugs of the sources it rests on, [] when none';
COMMENT ON COLUMN decisions.cited_rules IS 'the ids of the rules it rests on, [] when none';
COMMENT ON COLUMN decisions.cited_bindings IS 'the bindings it rests on, each <rule id> <tool> <key>, [] when none';
COMMENT ON COLUMN decisions.who IS 'who decided it';
COMMENT ON COLUMN decisions.decided_on IS 'the day, YYYY-MM-DD';
COMMENT ON COLUMN decisions.supersedes IS 'the decision this one replaces';
COMMENT ON COLUMN decisions.superseded_by IS 'the decision that replaced this one';
COMMENT ON COLUMN decisions.position IS 'where the decision stands among those of its day, from 1; none comes last';
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id VARCHAR NOT NULL CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  when_missing VARCHAR DEFAULT 'nothing' NOT NULL CHECK (when_missing IN ('refuse', 'warn', 'nothing')),
  PRIMARY KEY (dimension_id)
);
COMMENT ON TABLE dimensions IS 'dimensions are the ways a tag can say what a package or a file is. A name is a row value, never a table or a column.';
COMMENT ON COLUMN dimensions.dimension_id IS 'the dimension''s own name, read from the rulebook';
COMMENT ON COLUMN dimensions.description IS 'what the dimension tells about a package';
COMMENT ON COLUMN dimensions.when_missing IS 'what happens when a package has no tag of it';
CREATE TABLE IF NOT EXISTS document_scopes (
  document_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  PRIMARY KEY (document_id, scope_id)
);
COMMENT ON TABLE document_scopes IS 'the scopes a guide applies in';
COMMENT ON COLUMN document_scopes.document_id IS 'the thing that has the other';
COMMENT ON COLUMN document_scopes.scope_id IS 'the thing it has';
CREATE TABLE IF NOT EXISTS document_sections (
  document_id VARCHAR NOT NULL CHECK (document_id <> ''),
  n BIGINT NOT NULL CHECK (n >= 1),
  heading VARCHAR NOT NULL CHECK (heading <> ''),
  body VARCHAR NOT NULL CHECK (body <> ''),
  PRIMARY KEY (document_id, n)
);
COMMENT ON TABLE document_sections IS 'document_sections hold a document''s long text, one row for each section in the order it is read.';
COMMENT ON COLUMN document_sections.document_id IS 'the document';
COMMENT ON COLUMN document_sections.n IS 'the section''s position, from 1';
COMMENT ON COLUMN document_sections.heading IS 'its heading';
COMMENT ON COLUMN document_sections.body IS 'its text';
CREATE TABLE IF NOT EXISTS document_tags (
  document_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  PRIMARY KEY (document_id, tag_id)
);
COMMENT ON TABLE document_tags IS 'the tags a guide is filed under';
COMMENT ON COLUMN document_tags.document_id IS 'the thing that has the other';
COMMENT ON COLUMN document_tags.tag_id IS 'the thing it has';
CREATE TABLE IF NOT EXISTS documents (
  document_id VARCHAR NOT NULL CHECK (document_id <> ''),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  title VARCHAR NOT NULL CHECK (title <> ''),
  PRIMARY KEY (document_id)
);
COMMENT ON TABLE documents IS 'documents are the guides a rulebook carries, each one a source. The text of a document is in its sections, which are a table of their own.';
COMMENT ON COLUMN documents.document_id IS 'the document''s slug';
COMMENT ON COLUMN documents.source_id IS 'the source the document is';
COMMENT ON COLUMN documents.title IS 'what it is called';
CREATE TABLE IF NOT EXISTS example_pairs (
  rule_id VARCHAR NOT NULL,
  number BIGINT NOT NULL CHECK (number >= 1),
  target VARCHAR NOT NULL CHECK (target <> ''),
  PRIMARY KEY (rule_id, number)
);
COMMENT ON TABLE example_pairs IS 'example_pairs are the pairs of a rule, each one a good file and a bad one in a target type, which a proof run places at a binding''s pair path.';
COMMENT ON COLUMN example_pairs.rule_id IS 'the rule the pair is of';
COMMENT ON COLUMN example_pairs.number IS 'the pair''s folder number, from 1';
COMMENT ON COLUMN example_pairs.target IS 'the target type the pair is written in';
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, n)
);
COMMENT ON TABLE exemption_sources IS 'exemption_sources are what backs an exemption''s reason, in the shape of rule_sources without backs.';
COMMENT ON COLUMN exemption_sources.rule_id IS 'the exempted rule';
COMMENT ON COLUMN exemption_sources.scope_id IS 'the scope';
COMMENT ON COLUMN exemption_sources.n IS 'the position in the line''s sources list, from 1';
COMMENT ON COLUMN exemption_sources.source_id IS 'the source that backs it';
COMMENT ON COLUMN exemption_sources.location IS 'where in the source, when it says';
COMMENT ON COLUMN exemption_sources.says IS 'what the source says there, when quoted';
CREATE UNIQUE INDEX IF NOT EXISTS exemption_sources_reference ON exemption_sources (rule_id, scope_id, source_id, location);
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, scope_id)
);
COMMENT ON TABLE exemptions IS 'exemptions say a scope is exempt from a rule, and why.';
COMMENT ON COLUMN exemptions.rule_id IS 'the rule';
COMMENT ON COLUMN exemptions.scope_id IS 'the scope it does not apply in';
COMMENT ON COLUMN exemptions.reason IS 'why';
CREATE TABLE IF NOT EXISTS lock (
  only_row BIGINT DEFAULT 1 NOT NULL CHECK (only_row = 1),
  format BIGINT NOT NULL CHECK (format >= 1),
  release VARCHAR NOT NULL CHECK (release <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  fingerprint VARCHAR NOT NULL CHECK (fingerprint <> ''),
  commit VARCHAR CHECK (commit <> ''),
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE lock IS 'lock is the one row that says which release the project resolved to.';
COMMENT ON COLUMN lock.only_row IS '1: there is one row';
COMMENT ON COLUMN lock.format IS 'the number of the lock''s form, from 1';
COMMENT ON COLUMN lock.release IS 'the rulebook''s short name';
COMMENT ON COLUMN lock.version IS 'the release, a semantic version with no v';
COMMENT ON COLUMN lock.fingerprint IS 'the content hash of the release''s tree, as the pin holds it';
COMMENT ON COLUMN lock.commit IS 'the commit the release''s tag names, null for a release read from a folder';
CREATE TABLE IF NOT EXISTS lock_files (
  path VARCHAR NOT NULL CHECK (path <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
COMMENT ON TABLE lock_files IS 'the digest of each rule file of the release, by path';
COMMENT ON COLUMN lock_files.path IS 'the file''s slash-separated path';
COMMENT ON COLUMN lock_files.digest IS 'the file''s digest';
CREATE TABLE IF NOT EXISTS lock_plugins (
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE lock_plugins IS 'lock_plugins are the plugin entries the release resolved, by name.';
COMMENT ON COLUMN lock_plugins.name IS 'the plugin''s name';
COMMENT ON COLUMN lock_plugins.version IS 'the plugin''s version, a semantic version with no v';
COMMENT ON COLUMN lock_plugins.digest IS 'the digest of the plugin''s module';
CREATE TABLE IF NOT EXISTS lock_tools (
  path VARCHAR NOT NULL CHECK (path <> ''),
  digest VARCHAR NOT NULL CHECK (digest <> ''),
  PRIMARY KEY (path)
);
COMMENT ON TABLE lock_tools IS 'the digest of each tool file installed for the release, by path';
COMMENT ON COLUMN lock_tools.path IS 'the file''s slash-separated path';
COMMENT ON COLUMN lock_tools.digest IS 'the file''s digest';
CREATE TABLE IF NOT EXISTS places (
  place_id VARCHAR NOT NULL CHECK (place_id <> ''),
  shape VARCHAR NOT NULL CHECK (shape IN ('paths', 'sets', 'words')),
  line VARCHAR NOT NULL CHECK (line <> ''),
  example JSON,
  exempts BOOLEAN,
  one BOOLEAN,
  own_groups BOOLEAN,
  PRIMARY KEY (place_id)
);
COMMENT ON TABLE places IS 'places are what a project fills in about itself, for the options of a binding.';
COMMENT ON COLUMN places.place_id IS 'the place''s own name, assigned in the rulebook';
COMMENT ON COLUMN places.shape IS 'what the project gives: a list of paths, named groups of paths, or words';
COMMENT ON COLUMN places.line IS 'what the project is asked for, in one line';
COMMENT ON COLUMN places.example IS 'values in the place''s own shape that a prove run fills it with; never offered to a project';
COMMENT ON COLUMN places.exempts IS 'true where the rule does not hold in the place; missing otherwise';
COMMENT ON COLUMN places.one IS 'true where the project names exactly one thing; missing otherwise';
COMMENT ON COLUMN places.own_groups IS 'true where a project names groups of a set that the example has not; missing otherwise';
CREATE TABLE IF NOT EXISTS project_holds (
  project VARCHAR NOT NULL CHECK (project <> ''),
  body JSON NOT NULL,
  PRIMARY KEY (project)
);
COMMENT ON TABLE project_holds IS 'project_holds are the projects'' holds.json files, one row a project.';
COMMENT ON COLUMN project_holds.project IS 'the name the project''s holds file is kept under';
COMMENT ON COLUMN project_holds.body IS 'the project''s holds.json, whole';
CREATE TABLE IF NOT EXISTS row_rulebooks (
  table_name VARCHAR NOT NULL CHECK (table_name <> ''),
  row_id VARCHAR NOT NULL CHECK (row_id <> ''),
  rulebook VARCHAR NOT NULL CHECK (rulebook <> ''),
  content JSON,
  PRIMARY KEY (table_name, row_id, rulebook)
);
COMMENT ON TABLE row_rulebooks IS 'row_rulebooks names the rulebooks of a rule, and of each row that two rulebooks hold under one key with two contents. It is empty in a project on one rulebook.';
COMMENT ON COLUMN row_rulebooks.table_name IS 'the table the row is of';
COMMENT ON COLUMN row_rulebooks.row_id IS 'the row''s key in that table, its values parted by a space';
COMMENT ON COLUMN row_rulebooks.rulebook IS 'a rulebook that holds the row';
COMMENT ON COLUMN row_rulebooks.content IS 'the row as that rulebook holds it, where the rulebooks differ; null otherwise';
CREATE TABLE IF NOT EXISTS rule_aliases (
  alias VARCHAR NOT NULL,
  rule_id VARCHAR NOT NULL,
  PRIMARY KEY (alias)
);
COMMENT ON TABLE rule_aliases IS 'rule_aliases are the ids a rule had before it was renumbered.';
COMMENT ON COLUMN rule_aliases.alias IS 'an id the rule had before';
COMMENT ON COLUMN rule_aliases.rule_id IS 'the rule';
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id VARCHAR NOT NULL,
  definition VARCHAR CHECK (definition <> ''),
  pros VARCHAR[] NOT NULL,
  cons VARCHAR[] NOT NULL,
  decision VARCHAR CHECK (decision <> ''),
  PRIMARY KEY (rule_id)
);
COMMENT ON TABLE rule_reasoning IS 'rule_reasoning is why a rule is as it is: one row a rule.';
COMMENT ON COLUMN rule_reasoning.rule_id IS 'the rule';
COMMENT ON COLUMN rule_reasoning.definition IS 'what the rule means';
COMMENT ON COLUMN rule_reasoning.pros IS 'what is for it, [] when none';
COMMENT ON COLUMN rule_reasoning.cons IS 'what is against it, [] when none';
COMMENT ON COLUMN rule_reasoning.decision IS 'the decision that settled it, when one did';
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id VARCHAR NOT NULL,
  related_rule_id VARCHAR NOT NULL,
  relation VARCHAR NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation)
);
COMMENT ON TABLE rule_relations IS 'rule_relations say how a rule relates to another.';
COMMENT ON COLUMN rule_relations.rule_id IS 'the rule';
COMMENT ON COLUMN rule_relations.related_rule_id IS 'the rule it relates to';
COMMENT ON COLUMN rule_relations.relation IS 'how';
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  PRIMARY KEY (rule_id, scope_id)
);
COMMENT ON TABLE rule_scopes IS 'the scopes a rule applies in';
COMMENT ON COLUMN rule_scopes.rule_id IS 'the thing that has the other';
COMMENT ON COLUMN rule_scopes.scope_id IS 'the thing it has';
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id VARCHAR NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  backs VARCHAR NOT NULL CHECK (backs IN ('statement', 'check')),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, n)
);
COMMENT ON TABLE rule_sources IS 'rule_sources are what backs a rule: its statement or its check.';
COMMENT ON COLUMN rule_sources.rule_id IS 'the rule';
COMMENT ON COLUMN rule_sources.n IS 'the position in the line''s sources list, from 1';
COMMENT ON COLUMN rule_sources.source_id IS 'the source that backs it';
COMMENT ON COLUMN rule_sources.backs IS 'what it backs: the statement, or the check';
COMMENT ON COLUMN rule_sources.location IS 'where in the source, when it says';
COMMENT ON COLUMN rule_sources.says IS 'what the source says there, when quoted';
CREATE UNIQUE INDEX IF NOT EXISTS rule_sources_reference ON rule_sources (rule_id, source_id, backs, location);
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  PRIMARY KEY (rule_id, tag_id)
);
COMMENT ON TABLE rule_tags IS 'the tags a rule is filed under';
COMMENT ON COLUMN rule_tags.rule_id IS 'the thing that has the other';
COMMENT ON COLUMN rule_tags.tag_id IS 'the thing it has';
CREATE TABLE IF NOT EXISTS rulebook (
  only_row BIGINT DEFAULT 1 NOT NULL CHECK (only_row = 1),
  rule_file_dimensions VARCHAR[] NOT NULL,
  contract BIGINT NOT NULL CHECK (contract >= 1),
  language VARCHAR NOT NULL CHECK (language <> ''),
  kind VARCHAR NOT NULL CHECK (kind IN ('base', 'companion', 'fork', 'archived')),
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  min_engine VARCHAR CHECK (min_engine <> ''),
  docs_url VARCHAR CHECK (docs_url <> ''),
  explorer_url VARCHAR CHECK (explorer_url <> ''),
  docs_profile VARCHAR CHECK (docs_profile <> ''),
  statement_words BIGINT NOT NULL CHECK (statement_words >= 0),
  reasoning_words BIGINT NOT NULL CHECK (reasoning_words >= 0),
  contribution VARCHAR NOT NULL CHECK (contribution IN ('open', 'proposals', 'closed')),
  checker_second_reviewer BOOLEAN NOT NULL,
  checker_proof VARCHAR CHECK (checker_proof IN ('isolated', 'sandboxed')),
  decision_required BOOLEAN NOT NULL,
  trial_releases BIGINT NOT NULL CHECK (trial_releases >= 1),
  review_days BIGINT NOT NULL CHECK (review_days >= 1),
  presets_in_tree BOOLEAN,
  private BOOLEAN,
  size_guard_tokens BIGINT CHECK (size_guard_tokens >= 1),
  copy_threshold_rows BIGINT CHECK (copy_threshold_rows >= 1),
  agents_max_file_bytes BIGINT CHECK (agents_max_file_bytes >= 1),
  review_max_file_bytes BIGINT CHECK (review_max_file_bytes >= 1),
  require VARCHAR[],
  lock VARCHAR[],
  licence_rules VARCHAR NOT NULL CHECK (licence_rules <> ''),
  licence_checker_code VARCHAR CHECK (licence_checker_code <> ''),
  licence_presets VARCHAR CHECK (licence_presets <> ''),
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE rulebook IS 'rulebook is the one row that says who the rulebook is and how it is laid out in files.';
COMMENT ON COLUMN rulebook.only_row IS '1: there is one row';
COMMENT ON COLUMN rulebook.rule_file_dimensions IS 'the dimensions whose tag names a rule''s folder and file, in order';
COMMENT ON COLUMN rulebook.contract IS 'the contract version the files hold';
COMMENT ON COLUMN rulebook.language IS 'the authoritative language, a tag such as en';
COMMENT ON COLUMN rulebook.kind IS 'what the rulebook is';
COMMENT ON COLUMN rulebook.name IS 'the rulebook''s own name';
COMMENT ON COLUMN rulebook.version IS 'the release the files are';
COMMENT ON COLUMN rulebook.min_engine IS 'the oldest engine that reads the release';
COMMENT ON COLUMN rulebook.docs_url IS 'the base of the published pages, display only';
COMMENT ON COLUMN rulebook.explorer_url IS 'the base of the explorer''s pages, display only';
COMMENT ON COLUMN rulebook.docs_profile IS 'the docs profile taken when none is asked for';
COMMENT ON COLUMN rulebook.statement_words IS 'the most words a statement has, 0 for the engine''s own';
COMMENT ON COLUMN rulebook.reasoning_words IS 'the most words a rule''s reasoning has, 0 for the engine''s own';
COMMENT ON COLUMN rulebook.contribution IS 'how it takes changes from others';
COMMENT ON COLUMN rulebook.checker_second_reviewer IS 'true: checker code needs a second reviewer';
COMMENT ON COLUMN rulebook.checker_proof IS 'the level checker code is asked to reach';
COMMENT ON COLUMN rulebook.decision_required IS 'true: a change of a rule names a decision';
COMMENT ON COLUMN rulebook.trial_releases IS 'the releases a rule is on trial for';
COMMENT ON COLUMN rulebook.review_days IS 'the days between reviews of a rule';
COMMENT ON COLUMN rulebook.presets_in_tree IS 'false: the release makes the generated presets and none lies in the tree; left out or true: they lie in the tree';
COMMENT ON COLUMN rulebook.private IS 'true: the rules'' texts are built into no project whose pin does not say private';
COMMENT ON COLUMN rulebook.size_guard_tokens IS 'the size guard of an answer, in tokens; left out: gragas''s own';
COMMENT ON COLUMN rulebook.copy_threshold_rows IS 'the rows of a rulebook from which the store keeps a copy of it; left out: gragas''s own';
COMMENT ON COLUMN rulebook.agents_max_file_bytes IS 'the most bytes of the agent index and of each rule file for agents; left out: gragas''s own';
COMMENT ON COLUMN rulebook.review_max_file_bytes IS 'the most bytes of each file written for a reviewer; left out: gragas''s own';
COMMENT ON COLUMN rulebook.require IS 'the fields every line of a project that touches a rule of this rulebook must hold: reason, owner, approved_by, review_by; left out: none';
COMMENT ON COLUMN rulebook.lock IS 'the locked rules, each a rule''s id or subject:<name>, which a project takes as they are; left out: none';
COMMENT ON COLUMN rulebook.licence_rules IS 'the licence of the rules';
COMMENT ON COLUMN rulebook.licence_checker_code IS 'the licence of the checker code';
COMMENT ON COLUMN rulebook.licence_presets IS 'the licence of the presets';
CREATE TABLE IF NOT EXISTS rulebook_allows (
  rule_id VARCHAR NOT NULL CHECK (rule_id <> ''),
  project VARCHAR NOT NULL CHECK (project <> ''),
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  until_day VARCHAR NOT NULL CHECK (until_day <> ''),
  owner VARCHAR CHECK (owner <> ''),
  approved_by VARCHAR CHECK (approved_by <> ''),
  review_by VARCHAR CHECK (review_by <> ''),
  PRIMARY KEY (rule_id, project)
);
COMMENT ON TABLE rulebook_allows IS 'rulebook_allows are the lines of allow, each of which opens one locked rule for one project until a day.';
COMMENT ON COLUMN rulebook_allows.rule_id IS 'the locked rule it opens';
COMMENT ON COLUMN rulebook_allows.project IS 'the name in the pin of the project it opens the rule for';
COMMENT ON COLUMN rulebook_allows.reason IS 'why';
COMMENT ON COLUMN rulebook_allows.until_day IS 'the last day it holds, YYYY-MM-DD';
COMMENT ON COLUMN rulebook_allows.owner IS 'who answers for it';
COMMENT ON COLUMN rulebook_allows.approved_by IS 'who agreed to it, a recorded name that nothing verifies';
COMMENT ON COLUMN rulebook_allows.review_by IS 'the day to look at it again, YYYY-MM-DD';
CREATE TABLE IF NOT EXISTS rulebook_base (
  only_row BIGINT DEFAULT 1 NOT NULL CHECK (only_row = 1),
  other_rulebook VARCHAR NOT NULL CHECK (other_rulebook <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  source VARCHAR CHECK (source <> ''),
  fingerprint VARCHAR CHECK (fingerprint <> ''),
  publishers VARCHAR[] NOT NULL,
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE rulebook_base IS 'rulebook_base is the release the rulebook is built on, at most one row.';
COMMENT ON COLUMN rulebook_base.only_row IS '1: there is one row';
COMMENT ON COLUMN rulebook_base.other_rulebook IS 'the base';
COMMENT ON COLUMN rulebook_base.version IS 'the release of it that is read';
COMMENT ON COLUMN rulebook_base.source IS 'where it is fetched from';
COMMENT ON COLUMN rulebook_base.fingerprint IS 'the hash of its files, empty until a person writes it';
COMMENT ON COLUMN rulebook_base.publishers IS 'the publishers of its checker code said yes to';
CREATE TABLE IF NOT EXISTS rulebook_base_allows (
  other_rulebook VARCHAR NOT NULL CHECK (other_rulebook <> ''),
  rule_id VARCHAR NOT NULL CHECK (rule_id <> ''),
  project VARCHAR NOT NULL CHECK (project <> ''),
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  until_day VARCHAR NOT NULL CHECK (until_day <> ''),
  owner VARCHAR CHECK (owner <> ''),
  approved_by VARCHAR CHECK (approved_by <> ''),
  review_by VARCHAR CHECK (review_by <> ''),
  PRIMARY KEY (other_rulebook, rule_id, project)
);
COMMENT ON TABLE rulebook_base_allows IS 'rulebook_base_allows are the lines of allow of the layers below a release made on a base, each of which opens one lock of its own layer for one project until a day.';
COMMENT ON COLUMN rulebook_base_allows.other_rulebook IS 'the layer that wrote it';
COMMENT ON COLUMN rulebook_base_allows.rule_id IS 'the rule that layer locks and it opens';
COMMENT ON COLUMN rulebook_base_allows.project IS 'the name in the pin of the project it opens the rule for';
COMMENT ON COLUMN rulebook_base_allows.reason IS 'why';
COMMENT ON COLUMN rulebook_base_allows.until_day IS 'the last day it holds, YYYY-MM-DD';
COMMENT ON COLUMN rulebook_base_allows.owner IS 'who answers for it';
COMMENT ON COLUMN rulebook_base_allows.approved_by IS 'who agreed to it, a recorded name that nothing verifies';
COMMENT ON COLUMN rulebook_base_allows.review_by IS 'the day to look at it again, YYYY-MM-DD';
CREATE TABLE IF NOT EXISTS rulebook_bases (
  other_rulebook VARCHAR NOT NULL CHECK (other_rulebook <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  fingerprint VARCHAR NOT NULL CHECK (fingerprint <> ''),
  lock VARCHAR[],
  require VARCHAR[],
  require_rules VARCHAR[],
  PRIMARY KEY (other_rulebook)
);
COMMENT ON TABLE rulebook_bases IS 'rulebook_bases are the layers below a release made on a base, one row each.';
COMMENT ON COLUMN rulebook_bases.other_rulebook IS 'the layer';
COMMENT ON COLUMN rulebook_bases.version IS 'the release of it that was built on';
COMMENT ON COLUMN rulebook_bases.fingerprint IS 'the hash of its files';
COMMENT ON COLUMN rulebook_bases.lock IS 'the rules it locks, each by its id; left out: none';
COMMENT ON COLUMN rulebook_bases.require IS 'the fields it asks of every line of a project that touches one of its rules; left out: none';
COMMENT ON COLUMN rulebook_bases.require_rules IS 'the rules of its release, which are those it asks the fields of';
CREATE TABLE IF NOT EXISTS rulebook_owners (
  owner_id VARCHAR NOT NULL CHECK (owner_id <> ''),
  checker_publishers BOOLEAN NOT NULL,
  PRIMARY KEY (owner_id)
);
COMMENT ON TABLE rulebook_owners IS 'rulebook_owners are who owns the rulebook.';
COMMENT ON COLUMN rulebook_owners.owner_id IS 'the owner''s name';
COMMENT ON COLUMN rulebook_owners.checker_publishers IS 'true: the owner may publish checker code';
CREATE TABLE IF NOT EXISTS rules (
  rule_id VARCHAR NOT NULL CHECK (rule_id <> ''),
  statement VARCHAR NOT NULL CHECK (statement <> ''),
  strength VARCHAR NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status VARCHAR NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin VARCHAR NOT NULL CHECK (origin IN ('authored', 'imported', 'migrated')),
  replaced_by_rule_id VARCHAR CHECK (replaced_by_rule_id <> ''),
  review_by VARCHAR CHECK (review_by <> ''),
  zero_by VARCHAR CHECK (zero_by <> ''),
  files VARCHAR[],
  from_rulebook VARCHAR CHECK (from_rulebook <> ''),
  level VARCHAR CHECK (level IN ('error', 'warn', 'report')),
  PRIMARY KEY (rule_id)
);
COMMENT ON TABLE rules IS 'rules are the rules themselves, the short fields. The reasoning, the links and the sources are tables of their own.';
COMMENT ON COLUMN rules.rule_id IS 'the rule''s own name';
COMMENT ON COLUMN rules.statement IS 'what the rule says';
COMMENT ON COLUMN rules.strength IS 'how binding the rule is';
COMMENT ON COLUMN rules.status IS 'where it is in its life';
COMMENT ON COLUMN rules.origin IS 'written for this rulebook, carried from an older one, or borrowed from an import';
COMMENT ON COLUMN rules.replaced_by_rule_id IS 'the rule that replaces this one, when it is retired';
COMMENT ON COLUMN rules.review_by IS 'the day the rule is to be reviewed by, YYYY-MM-DD; a release''s health numbers count a date past';
COMMENT ON COLUMN rules.zero_by IS 'the day by which a binding is to hold the rule, YYYY-MM-DD; a must or should rule still planned after it is a finding';
COMMENT ON COLUMN rules.files IS 'the path patterns of the files the rule is about, or "repository" alone for the repository as a whole; none: not said';
COMMENT ON COLUMN rules.from_rulebook IS 'the rulebook of a base the rule was written in, null for the rulebook''s own';
COMMENT ON COLUMN rules.level IS 'the level a rulebook on a base gives the rule where no project''s line says another; null: not said';
CREATE TABLE IF NOT EXISTS saved_queries (
  name VARCHAR NOT NULL CHECK (name <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  sql VARCHAR NOT NULL CHECK (sql <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE saved_queries IS 'saved_queries is the row of a query run by its name. No file of a rulebook''s folder fills it.';
COMMENT ON COLUMN saved_queries.name IS 'what the query is run by';
COMMENT ON COLUMN saved_queries.description IS 'what the query answers';
COMMENT ON COLUMN saved_queries.sql IS 'the one SELECT that answers it';
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id VARCHAR NOT NULL,
  tag_id VARCHAR NOT NULL,
  is_excluded BOOLEAN NOT NULL,
  PRIMARY KEY (scope_id, tag_id)
);
COMMENT ON TABLE scope_tags IS 'scope_tags are the tags a scope requires or excludes.';
COMMENT ON COLUMN scope_tags.scope_id IS 'the scope';
COMMENT ON COLUMN scope_tags.tag_id IS 'the tag';
COMMENT ON COLUMN scope_tags.is_excluded IS 'true: the scope holds only where the tag is absent';
CREATE TABLE IF NOT EXISTS scopes (
  scope_id VARCHAR NOT NULL CHECK (scope_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  PRIMARY KEY (scope_id)
);
COMMENT ON TABLE scopes IS 'scopes are the places a rule applies: a set of tags a package or a file must hold, or must not.';
COMMENT ON COLUMN scopes.scope_id IS 'the scope''s own name, assigned in the rulebook';
COMMENT ON COLUMN scopes.description IS 'where it applies';
CREATE TABLE IF NOT EXISTS sources (
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  kind VARCHAR NOT NULL CHECK (kind IN ('standard', 'guide', 'study', 'incident', 'decision-record', 'vendor-document', 'own-decision')),
  title VARCHAR NOT NULL CHECK (title <> ''),
  locator VARCHAR NOT NULL CHECK (locator <> ''),
  attribution VARCHAR CHECK (attribution <> ''),
  verified VARCHAR CHECK (verified <> ''),
  PRIMARY KEY (source_id)
);
COMMENT ON TABLE sources IS 'sources are the things the rules cite: a standard, a guide, a study, an incident, a decision record, a vendor''s document or an own decision.';
COMMENT ON COLUMN sources.source_id IS 'the source''s slug, which a citation names';
COMMENT ON COLUMN sources.kind IS 'what it is';
COMMENT ON COLUMN sources.title IS 'what it is called';
COMMENT ON COLUMN sources.locator IS 'where it is: a URL, an ISBN, a DOI, an RFC or a decision slug';
COMMENT ON COLUMN sources.attribution IS 'who wrote it, when credited';
COMMENT ON COLUMN sources.verified IS 'the day someone opened it, YYYY-MM-DD';
CREATE SEQUENCE IF NOT EXISTS tag_matchers_matcher_id_seq;
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id BIGINT DEFAULT nextval('tag_matchers_matcher_id_seq') NOT NULL,
  tag_id VARCHAR NOT NULL,
  matcher_kind VARCHAR NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared') AND ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '') OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> ''))),
  pattern VARCHAR,
  name VARCHAR,
  PRIMARY KEY (matcher_id)
);
COMMENT ON TABLE tag_matchers IS 'tag_matchers say how a tag is given to a file or a package.';
COMMENT ON COLUMN tag_matchers.matcher_id IS 'the database numbers a matcher';
COMMENT ON COLUMN tag_matchers.tag_id IS 'the tag the matcher gives';
COMMENT ON COLUMN tag_matchers.matcher_kind IS 'how: a path, a file present, a dependency or a declaration';
COMMENT ON COLUMN tag_matchers.pattern IS 'the glob, for a path or a file';
COMMENT ON COLUMN tag_matchers.name IS 'the dependency or the declared name';
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id VARCHAR NOT NULL,
  related_tag_id VARCHAR NOT NULL,
  relation VARCHAR NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation)
);
COMMENT ON TABLE tag_relations IS 'tag_relations say what a tag implies: a tag that implies another holds it too.';
COMMENT ON COLUMN tag_relations.tag_id IS 'the tag that implies';
COMMENT ON COLUMN tag_relations.related_tag_id IS 'the tag it implies';
COMMENT ON COLUMN tag_relations.relation IS 'the one relation there is';
CREATE TABLE IF NOT EXISTS tag_terms (
  tag_id VARCHAR NOT NULL,
  term VARCHAR NOT NULL CHECK (term <> ''),
  PRIMARY KEY (tag_id, term)
);
COMMENT ON TABLE tag_terms IS 'tag_terms are the words a search for a tag also matches: free text, one row a word. No file of a rulebook''s folder fills it.';
COMMENT ON COLUMN tag_terms.tag_id IS 'the tag the word finds';
COMMENT ON COLUMN tag_terms.term IS 'the word';
CREATE TABLE IF NOT EXISTS tags (
  tag_id VARCHAR NOT NULL CHECK (tag_id <> ''),
  dimension_id VARCHAR NOT NULL CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  position BIGINT CHECK (position >= 1),
  name VARCHAR CHECK (name <> ''),
  line VARCHAR CHECK (line <> ''),
  PRIMARY KEY (tag_id)
);
COMMENT ON TABLE tags IS 'tags are the values of a dimension a package or a file can hold.';
COMMENT ON COLUMN tags.tag_id IS 'the tag''s own name';
COMMENT ON COLUMN tags.dimension_id IS 'the dimension the tag is a value of';
COMMENT ON COLUMN tags.description IS 'what holding the tag says';
COMMENT ON COLUMN tags.position IS 'where the tag stands among its siblings, from 1; none comes last';
COMMENT ON COLUMN tags.name IS 'what the tag is called, when not by its description';
COMMENT ON COLUMN tags.line IS 'what the rules filed under the tag are about, in one line';
CREATE TABLE IF NOT EXISTS terms (
  term_id VARCHAR NOT NULL CHECK (term_id <> ''),
  definition VARCHAR NOT NULL CHECK (definition <> ''),
  literal VARCHAR CHECK (literal <> ''),
  status VARCHAR DEFAULT 'active' NOT NULL CHECK (status IN ('active', 'retired')),
  PRIMARY KEY (term_id)
);
COMMENT ON TABLE terms IS 'terms are the words a rulebook defines once.';
COMMENT ON COLUMN terms.term_id IS 'the term''s slug';
COMMENT ON COLUMN terms.definition IS 'what the word means';
COMMENT ON COLUMN terms.literal IS 'the header name, package or other literal it stands for';
COMMENT ON COLUMN terms.status IS 'a retired term stays in the file and no statement may use it';
CREATE TABLE IF NOT EXISTS tested_adapters (
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE tested_adapters IS 'tested_adapters are the adapters, and their versions, the rulebook was tested on.';
COMMENT ON COLUMN tested_adapters.name IS 'the adapter';
COMMENT ON COLUMN tested_adapters.version IS 'the version it was tested at';
CREATE TABLE IF NOT EXISTS tested_plugins (
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE tested_plugins IS 'tested_plugins are the plugins, and their versions, the rulebook was tested on. The lock_plugins table is a project''s lock, so no key points at it.';
COMMENT ON COLUMN tested_plugins.name IS 'the plugin';
COMMENT ON COLUMN tested_plugins.version IS 'the version it was tested at';
CREATE TABLE IF NOT EXISTS tested_tools (
  tool_id VARCHAR NOT NULL CHECK (tool_id <> ''),
  version VARCHAR NOT NULL CHECK (version <> ''),
  PRIMARY KEY (tool_id)
);
COMMENT ON TABLE tested_tools IS 'tested_tools are the tools, and their versions, the rulebook was tested on.';
COMMENT ON COLUMN tested_tools.tool_id IS 'the tool';
COMMENT ON COLUMN tested_tools.version IS 'the version it was tested at';
CREATE TABLE IF NOT EXISTS tools (
  tool_id VARCHAR NOT NULL CHECK (tool_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  hand_written_presets BOOLEAN NOT NULL,
  parts VARCHAR[],
  PRIMARY KEY (tool_id)
);
COMMENT ON TABLE tools IS 'tools are the checking tools a binding names, by their slug.';
COMMENT ON COLUMN tools.tool_id IS 'the tool''s slug';
COMMENT ON COLUMN tools.description IS 'what the tool checks';
COMMENT ON COLUMN tools.hand_written_presets IS 'true: the tool''s presets are written by hand, not rendered';
COMMENT ON COLUMN tools.parts IS 'the parts the tool is for, by slug; none: every project, so no file of it is left out';
