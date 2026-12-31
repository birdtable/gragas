CREATE TABLE IF NOT EXISTS bindings (
  rule_id TEXT NOT NULL,
  n BIGINT NOT NULL CHECK (n >= 1),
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
  rung BIGINT NOT NULL CHECK (rung >= 0 AND rung <= 6),
  run_point TEXT NOT NULL CHECK (run_point IN ('edit', 'commit', 'push', 'land', 'review', 'release', 'deploy')),
  remedy TEXT CHECK (remedy <> ''),
  pair BIGINT CHECK (pair >= 1),
  pair_path TEXT CHECK (pair_path <> ''),
  tightens TEXT CHECK (tightens <> ''),
  checker TEXT CHECK (checker <> ''),
  owner TEXT,
  PRIMARY KEY (rule_id, n)
);
COMMENT ON TABLE bindings IS E'bindings are the checks that hold a rule, one per tool entry. A binding''s entry and its value are named entry and entry_value, since key and value are reserved words. The rule''s line carries no position for a binding, so n is derived at load from its place in the list, as a source''s is.';
COMMENT ON COLUMN bindings.rule_id IS E'the rule the binding holds';
COMMENT ON COLUMN bindings.n IS E'the binding''s position in the rule''s list, from 1';
COMMENT ON COLUMN bindings.tool_id IS E'the tool that checks';
COMMENT ON COLUMN bindings.target IS E'the target type the tool is run on';
COMMENT ON COLUMN bindings.entry IS E'the tool''s entry; at rung 6 the review question';
COMMENT ON COLUMN bindings.entry_value IS E'the entry''s value, any value, as JSON';
COMMENT ON COLUMN bindings.options IS E'the entry''s options, a mapping, as JSON';
COMMENT ON COLUMN bindings.severity IS E'error, warning, info or off';
COMMENT ON COLUMN bindings.reason IS E'why the entry is off';
COMMENT ON COLUMN bindings.misses IS E'what of the rule the entry does not check, and empty where it holds the whole rule';
COMMENT ON COLUMN bindings.no_tool IS E'why no tool can judge the rule, on a review binding, and empty where a tool may come to check it';
COMMENT ON COLUMN bindings.fills IS E'the options a project''s places fill, as JSON: the place''s id by the option''s path';
COMMENT ON COLUMN bindings.shown_by IS E'what shows that a project has what a waiting binding is about, as JSON: a list of path patterns and dependency names';
COMMENT ON COLUMN bindings.rung IS E'0 an upstream preset to 6 a review';
COMMENT ON COLUMN bindings.run_point IS E'when it runs';
COMMENT ON COLUMN bindings.remedy IS E'the tool''s fixer, named and never run';
COMMENT ON COLUMN bindings.pair IS E'the number of the pair that proves the binding';
COMMENT ON COLUMN bindings.pair_path IS E'the path the pair stands at in the fixture it runs in';
COMMENT ON COLUMN bindings.tightens IS E'the rule of a parent or an import this binding tightens';
COMMENT ON COLUMN bindings.checker IS E'the checker-code declaration the entry comes from';
COMMENT ON COLUMN bindings.owner IS E'what, place and per of the one place the rule gives the ban''s subject to, as JSON';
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
  position BIGINT CHECK (position >= 1),
  PRIMARY KEY (decision_id)
);
COMMENT ON TABLE decisions IS E'decisions are what was decided, with the reasons. What a decision cites, the sources, the rules and the bindings, are lists of names.';
COMMENT ON COLUMN decisions.decision_id IS E'the decision''s slug, which history and rules name';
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
COMMENT ON COLUMN decisions.position IS E'where the decision stands among those of its day, from 1; none comes last';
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
CREATE TABLE IF NOT EXISTS document_scopes (
  document_id TEXT NOT NULL,
  scope_id TEXT NOT NULL,
  PRIMARY KEY (document_id, scope_id)
);
COMMENT ON TABLE document_scopes IS E'the scopes a guide applies in';
COMMENT ON COLUMN document_scopes.document_id IS E'the thing that has the other';
COMMENT ON COLUMN document_scopes.scope_id IS E'the thing it has';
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
CREATE TABLE IF NOT EXISTS document_tags (
  document_id TEXT NOT NULL,
  tag_id TEXT NOT NULL,
  PRIMARY KEY (document_id, tag_id)
);
COMMENT ON TABLE document_tags IS E'the tags a guide is filed under';
COMMENT ON COLUMN document_tags.document_id IS E'the thing that has the other';
COMMENT ON COLUMN document_tags.tag_id IS E'the thing it has';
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
CREATE TABLE IF NOT EXISTS example_pairs (
  rule_id TEXT NOT NULL,
  number BIGINT NOT NULL CHECK (number >= 1),
  target TEXT NOT NULL CHECK (target <> ''),
  PRIMARY KEY (rule_id, number)
);
COMMENT ON TABLE example_pairs IS E'example_pairs are the pairs of a rule, each one a good file and a bad one in a target type, which a proof run places at a binding''s pair path.';
COMMENT ON COLUMN example_pairs.rule_id IS E'the rule the pair is of';
COMMENT ON COLUMN example_pairs.number IS E'the pair''s folder number, from 1';
COMMENT ON COLUMN example_pairs.target IS E'the target type the pair is written in';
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
CREATE TABLE IF NOT EXISTS places (
  place_id TEXT NOT NULL CHECK (place_id <> ''),
  shape TEXT NOT NULL CHECK (shape IN ('paths', 'sets', 'words')),
  line TEXT NOT NULL CHECK (line <> ''),
  example TEXT,
  exempts BIGINT CHECK (exempts IN (0, 1)),
  one BIGINT CHECK (one IN (0, 1)),
  own_groups BIGINT CHECK (own_groups IN (0, 1)),
  PRIMARY KEY (place_id)
);
COMMENT ON TABLE places IS E'places are what a project fills in about itself, for the options of a binding.';
COMMENT ON COLUMN places.place_id IS E'the place''s own name, assigned in the rulebook';
COMMENT ON COLUMN places.shape IS E'what the project gives: a list of paths, named groups of paths, or words';
COMMENT ON COLUMN places.line IS E'what the project is asked for, in one line';
COMMENT ON COLUMN places.example IS E'values in the place''s own shape that a prove run fills it with; never offered to a project';
COMMENT ON COLUMN places.exempts IS E'true where the rule does not hold in the place; missing otherwise';
COMMENT ON COLUMN places.one IS E'true where the project names exactly one thing; missing otherwise';
COMMENT ON COLUMN places.own_groups IS E'true where a project names groups of a set that the example has not; missing otherwise';
CREATE TABLE IF NOT EXISTS project_holds (
  project TEXT NOT NULL CHECK (project <> ''),
  body TEXT NOT NULL,
  PRIMARY KEY (project)
);
COMMENT ON TABLE project_holds IS E'project_holds are the projects'' holds.json files, one row a project.';
COMMENT ON COLUMN project_holds.project IS E'the name the project''s holds file is kept under';
COMMENT ON COLUMN project_holds.body IS E'the project''s holds.json, whole';
CREATE TABLE IF NOT EXISTS row_rulebooks (
  table_name TEXT NOT NULL CHECK (table_name <> ''),
  row_id TEXT NOT NULL CHECK (row_id <> ''),
  rulebook TEXT NOT NULL CHECK (rulebook <> ''),
  content TEXT,
  PRIMARY KEY (table_name, row_id, rulebook)
);
COMMENT ON TABLE row_rulebooks IS E'row_rulebooks names the rulebooks of a rule, and of each row that two rulebooks hold under one key with two contents. It is empty in a project on one rulebook.';
COMMENT ON COLUMN row_rulebooks.table_name IS E'the table the row is of';
COMMENT ON COLUMN row_rulebooks.row_id IS E'the row''s key in that table, its values parted by a space';
COMMENT ON COLUMN row_rulebooks.rulebook IS E'a rulebook that holds the row';
COMMENT ON COLUMN row_rulebooks.content IS E'the row as that rulebook holds it, where the rulebooks differ; null otherwise';
CREATE TABLE IF NOT EXISTS rule_aliases (
  alias TEXT NOT NULL,
  rule_id TEXT NOT NULL,
  PRIMARY KEY (alias)
);
COMMENT ON TABLE rule_aliases IS E'rule_aliases are the ids a rule had before it was renumbered.';
COMMENT ON COLUMN rule_aliases.alias IS E'an id the rule had before';
COMMENT ON COLUMN rule_aliases.rule_id IS E'the rule';
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id TEXT NOT NULL,
  definition TEXT CHECK (definition <> ''),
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
  contract BIGINT NOT NULL CHECK (contract >= 1),
  language TEXT NOT NULL CHECK (language <> ''),
  kind TEXT NOT NULL CHECK (kind IN ('base', 'companion', 'fork', 'archived')),
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  min_engine TEXT CHECK (min_engine <> ''),
  docs_url TEXT CHECK (docs_url <> ''),
  explorer_url TEXT CHECK (explorer_url <> ''),
  docs_profile TEXT CHECK (docs_profile <> ''),
  statement_words BIGINT NOT NULL CHECK (statement_words >= 0),
  reasoning_words BIGINT NOT NULL CHECK (reasoning_words >= 0),
  contribution TEXT NOT NULL CHECK (contribution IN ('open', 'proposals', 'closed')),
  checker_second_reviewer BIGINT NOT NULL CHECK (checker_second_reviewer IN (0, 1)),
  checker_proof TEXT CHECK (checker_proof IN ('isolated', 'sandboxed')),
  decision_required BIGINT NOT NULL CHECK (decision_required IN (0, 1)),
  trial_releases BIGINT NOT NULL CHECK (trial_releases >= 1),
  review_days BIGINT NOT NULL CHECK (review_days >= 1),
  presets_in_tree BIGINT CHECK (presets_in_tree IN (0, 1)),
  private BIGINT CHECK (private IN (0, 1)),
  size_guard_tokens BIGINT CHECK (size_guard_tokens >= 1),
  copy_threshold_rows BIGINT CHECK (copy_threshold_rows >= 1),
  agents_max_file_bytes BIGINT CHECK (agents_max_file_bytes >= 1),
  review_max_file_bytes BIGINT CHECK (review_max_file_bytes >= 1),
  require TEXT,
  lock TEXT,
  licence_rules TEXT NOT NULL CHECK (licence_rules <> ''),
  licence_checker_code TEXT CHECK (licence_checker_code <> ''),
  licence_presets TEXT CHECK (licence_presets <> ''),
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE rulebook IS E'rulebook is the one row that says who the rulebook is and how it is laid out in files.';
COMMENT ON COLUMN rulebook.only_row IS E'1: there is one row';
COMMENT ON COLUMN rulebook.rule_file_dimensions IS E'the dimensions whose tag names a rule''s folder and file, in order';
COMMENT ON COLUMN rulebook.contract IS E'the contract version the files hold';
COMMENT ON COLUMN rulebook.language IS E'the authoritative language, a tag such as en';
COMMENT ON COLUMN rulebook.kind IS E'what the rulebook is';
COMMENT ON COLUMN rulebook.name IS E'the rulebook''s own name';
COMMENT ON COLUMN rulebook.version IS E'the release the files are';
COMMENT ON COLUMN rulebook.min_engine IS E'the oldest engine that reads the release';
COMMENT ON COLUMN rulebook.docs_url IS E'the base of the published pages, display only';
COMMENT ON COLUMN rulebook.explorer_url IS E'the base of the explorer''s pages, display only';
COMMENT ON COLUMN rulebook.docs_profile IS E'the docs profile taken when none is asked for';
COMMENT ON COLUMN rulebook.statement_words IS E'the most words a statement has, 0 for the engine''s own';
COMMENT ON COLUMN rulebook.reasoning_words IS E'the most words a rule''s reasoning has, 0 for the engine''s own';
COMMENT ON COLUMN rulebook.contribution IS E'how it takes changes from others';
COMMENT ON COLUMN rulebook.checker_second_reviewer IS E'true: checker code needs a second reviewer';
COMMENT ON COLUMN rulebook.checker_proof IS E'the level checker code is asked to reach';
COMMENT ON COLUMN rulebook.decision_required IS E'true: a change of a rule names a decision';
COMMENT ON COLUMN rulebook.trial_releases IS E'the releases a rule is on trial for';
COMMENT ON COLUMN rulebook.review_days IS E'the days between reviews of a rule';
COMMENT ON COLUMN rulebook.presets_in_tree IS E'false: the release makes the generated presets and none lies in the tree; left out or true: they lie in the tree';
COMMENT ON COLUMN rulebook.private IS E'true: the rules'' texts are built into no project whose pin does not say private';
COMMENT ON COLUMN rulebook.size_guard_tokens IS E'the size guard of an answer, in tokens; left out: gragas''s own';
COMMENT ON COLUMN rulebook.copy_threshold_rows IS E'the rows of a rulebook from which the store keeps a copy of it; left out: gragas''s own';
COMMENT ON COLUMN rulebook.agents_max_file_bytes IS E'the most bytes of the agent index and of each rule file for agents; left out: gragas''s own';
COMMENT ON COLUMN rulebook.review_max_file_bytes IS E'the most bytes of each file written for a reviewer; left out: gragas''s own';
COMMENT ON COLUMN rulebook.require IS E'the fields every line of a project that touches a rule of this rulebook must hold: reason, owner, approved_by, review_by; left out: none';
COMMENT ON COLUMN rulebook.lock IS E'the locked rules, each a rule''s id or subject:<name>, which a project takes as they are; left out: none';
COMMENT ON COLUMN rulebook.licence_rules IS E'the licence of the rules';
COMMENT ON COLUMN rulebook.licence_checker_code IS E'the licence of the checker code';
COMMENT ON COLUMN rulebook.licence_presets IS E'the licence of the presets';
CREATE TABLE IF NOT EXISTS rulebook_allows (
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  project TEXT NOT NULL CHECK (project <> ''),
  reason TEXT NOT NULL CHECK (reason <> ''),
  until_day TEXT NOT NULL CHECK (until_day <> ''),
  owner TEXT CHECK (owner <> ''),
  approved_by TEXT CHECK (approved_by <> ''),
  review_by TEXT CHECK (review_by <> ''),
  PRIMARY KEY (rule_id, project)
);
COMMENT ON TABLE rulebook_allows IS E'rulebook_allows are the lines of allow, each of which opens one locked rule for one project until a day.';
COMMENT ON COLUMN rulebook_allows.rule_id IS E'the locked rule it opens';
COMMENT ON COLUMN rulebook_allows.project IS E'the name in the pin of the project it opens the rule for';
COMMENT ON COLUMN rulebook_allows.reason IS E'why';
COMMENT ON COLUMN rulebook_allows.until_day IS E'the last day it holds, YYYY-MM-DD';
COMMENT ON COLUMN rulebook_allows.owner IS E'who answers for it';
COMMENT ON COLUMN rulebook_allows.approved_by IS E'who agreed to it, a recorded name that nothing verifies';
COMMENT ON COLUMN rulebook_allows.review_by IS E'the day to look at it again, YYYY-MM-DD';
CREATE TABLE IF NOT EXISTS rulebook_base (
  only_row BIGINT NOT NULL DEFAULT 1 CHECK (only_row = 1),
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  source TEXT CHECK (source <> ''),
  fingerprint TEXT CHECK (fingerprint <> ''),
  publishers TEXT NOT NULL,
  PRIMARY KEY (only_row)
);
COMMENT ON TABLE rulebook_base IS E'rulebook_base is the release the rulebook is built on, at most one row.';
COMMENT ON COLUMN rulebook_base.only_row IS E'1: there is one row';
COMMENT ON COLUMN rulebook_base.other_rulebook IS E'the base';
COMMENT ON COLUMN rulebook_base.version IS E'the release of it that is read';
COMMENT ON COLUMN rulebook_base.source IS E'where it is fetched from';
COMMENT ON COLUMN rulebook_base.fingerprint IS E'the hash of its files, empty until a person writes it';
COMMENT ON COLUMN rulebook_base.publishers IS E'the publishers of its checker code said yes to';
CREATE TABLE IF NOT EXISTS rulebook_base_allows (
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  rule_id TEXT NOT NULL CHECK (rule_id <> ''),
  project TEXT NOT NULL CHECK (project <> ''),
  reason TEXT NOT NULL CHECK (reason <> ''),
  until_day TEXT NOT NULL CHECK (until_day <> ''),
  owner TEXT CHECK (owner <> ''),
  approved_by TEXT CHECK (approved_by <> ''),
  review_by TEXT CHECK (review_by <> ''),
  PRIMARY KEY (other_rulebook, rule_id, project)
);
COMMENT ON TABLE rulebook_base_allows IS E'rulebook_base_allows are the lines of allow of the layers below a release made on a base, each of which opens one lock of its own layer for one project until a day.';
COMMENT ON COLUMN rulebook_base_allows.other_rulebook IS E'the layer that wrote it';
COMMENT ON COLUMN rulebook_base_allows.rule_id IS E'the rule that layer locks and it opens';
COMMENT ON COLUMN rulebook_base_allows.project IS E'the name in the pin of the project it opens the rule for';
COMMENT ON COLUMN rulebook_base_allows.reason IS E'why';
COMMENT ON COLUMN rulebook_base_allows.until_day IS E'the last day it holds, YYYY-MM-DD';
COMMENT ON COLUMN rulebook_base_allows.owner IS E'who answers for it';
COMMENT ON COLUMN rulebook_base_allows.approved_by IS E'who agreed to it, a recorded name that nothing verifies';
COMMENT ON COLUMN rulebook_base_allows.review_by IS E'the day to look at it again, YYYY-MM-DD';
CREATE TABLE IF NOT EXISTS rulebook_bases (
  other_rulebook TEXT NOT NULL CHECK (other_rulebook <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  fingerprint TEXT NOT NULL CHECK (fingerprint <> ''),
  lock TEXT,
  require TEXT,
  require_rules TEXT,
  PRIMARY KEY (other_rulebook)
);
COMMENT ON TABLE rulebook_bases IS E'rulebook_bases are the layers below a release made on a base, one row each.';
COMMENT ON COLUMN rulebook_bases.other_rulebook IS E'the layer';
COMMENT ON COLUMN rulebook_bases.version IS E'the release of it that was built on';
COMMENT ON COLUMN rulebook_bases.fingerprint IS E'the hash of its files';
COMMENT ON COLUMN rulebook_bases.lock IS E'the rules it locks, each by its id; left out: none';
COMMENT ON COLUMN rulebook_bases.require IS E'the fields it asks of every line of a project that touches one of its rules; left out: none';
COMMENT ON COLUMN rulebook_bases.require_rules IS E'the rules of its release, which are those it asks the fields of';
CREATE TABLE IF NOT EXISTS rulebook_owners (
  owner_id TEXT NOT NULL CHECK (owner_id <> ''),
  checker_publishers BIGINT NOT NULL CHECK (checker_publishers IN (0, 1)),
  PRIMARY KEY (owner_id)
);
COMMENT ON TABLE rulebook_owners IS E'rulebook_owners are who owns the rulebook.';
COMMENT ON COLUMN rulebook_owners.owner_id IS E'the owner''s name';
COMMENT ON COLUMN rulebook_owners.checker_publishers IS E'true: the owner may publish checker code';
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
  PRIMARY KEY (rule_id)
);
COMMENT ON TABLE rules IS E'rules are the rules themselves, the short fields. The reasoning, the links and the sources are tables of their own.';
COMMENT ON COLUMN rules.rule_id IS E'the rule''s own name';
COMMENT ON COLUMN rules.statement IS E'what the rule says';
COMMENT ON COLUMN rules.strength IS E'how binding the rule is';
COMMENT ON COLUMN rules.status IS E'where it is in its life';
COMMENT ON COLUMN rules.origin IS E'written for this rulebook, carried from an older one, or borrowed from an import';
COMMENT ON COLUMN rules.replaced_by_rule_id IS E'the rule that replaces this one, when it is retired';
COMMENT ON COLUMN rules.review_by IS E'the day the rule is to be reviewed by, YYYY-MM-DD; a release''s health numbers count a date past';
COMMENT ON COLUMN rules.zero_by IS E'the day by which a binding is to hold the rule, YYYY-MM-DD; a must or should rule still planned after it is a finding';
COMMENT ON COLUMN rules.files IS E'the path patterns of the files the rule is about, or "repository" alone for the repository as a whole; none: not said';
COMMENT ON COLUMN rules.from_rulebook IS E'the rulebook of a base the rule was written in, null for the rulebook''s own';
COMMENT ON COLUMN rules.level IS E'the level a rulebook on a base gives the rule where no project''s line says another; null: not said';
CREATE TABLE IF NOT EXISTS saved_queries (
  name TEXT NOT NULL CHECK (name <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  sql TEXT NOT NULL CHECK (sql <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE saved_queries IS E'saved_queries is the row of a query run by its name. No file of a rulebook''s folder fills it.';
COMMENT ON COLUMN saved_queries.name IS E'what the query is run by';
COMMENT ON COLUMN saved_queries.description IS E'what the query answers';
COMMENT ON COLUMN saved_queries.sql IS E'the one SELECT that answers it';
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
COMMENT ON TABLE tag_terms IS E'tag_terms are the words a search for a tag also matches: free text, one row a word. No file of a rulebook''s folder fills it.';
COMMENT ON COLUMN tag_terms.tag_id IS E'the tag the word finds';
COMMENT ON COLUMN tag_terms.term IS E'the word';
CREATE TABLE IF NOT EXISTS tags (
  tag_id TEXT NOT NULL CHECK (tag_id <> ''),
  dimension_id TEXT NOT NULL CHECK (dimension_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  position BIGINT CHECK (position >= 1),
  name TEXT CHECK (name <> ''),
  line TEXT CHECK (line <> ''),
  PRIMARY KEY (tag_id)
);
COMMENT ON TABLE tags IS E'tags are the values of a dimension a package or a file can hold.';
COMMENT ON COLUMN tags.tag_id IS E'the tag''s own name';
COMMENT ON COLUMN tags.dimension_id IS E'the dimension the tag is a value of';
COMMENT ON COLUMN tags.description IS E'what holding the tag says';
COMMENT ON COLUMN tags.position IS E'where the tag stands among its siblings, from 1; none comes last';
COMMENT ON COLUMN tags.name IS E'what the tag is called, when not by its description';
COMMENT ON COLUMN tags.line IS E'what the rules filed under the tag are about, in one line';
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
CREATE TABLE IF NOT EXISTS tested_adapters (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE tested_adapters IS E'tested_adapters are the adapters, and their versions, the rulebook was tested on.';
COMMENT ON COLUMN tested_adapters.name IS E'the adapter';
COMMENT ON COLUMN tested_adapters.version IS E'the version it was tested at';
CREATE TABLE IF NOT EXISTS tested_plugins (
  name TEXT NOT NULL CHECK (name <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (name)
);
COMMENT ON TABLE tested_plugins IS E'tested_plugins are the plugins, and their versions, the rulebook was tested on. The lock_plugins table is a project''s lock, so no key points at it.';
COMMENT ON COLUMN tested_plugins.name IS E'the plugin';
COMMENT ON COLUMN tested_plugins.version IS E'the version it was tested at';
CREATE TABLE IF NOT EXISTS tested_tools (
  tool_id TEXT NOT NULL CHECK (tool_id <> ''),
  version TEXT NOT NULL CHECK (version <> ''),
  PRIMARY KEY (tool_id)
);
COMMENT ON TABLE tested_tools IS E'tested_tools are the tools, and their versions, the rulebook was tested on.';
COMMENT ON COLUMN tested_tools.tool_id IS E'the tool';
COMMENT ON COLUMN tested_tools.version IS E'the version it was tested at';
CREATE TABLE IF NOT EXISTS tools (
  tool_id TEXT NOT NULL CHECK (tool_id <> ''),
  description TEXT NOT NULL CHECK (description <> ''),
  hand_written_presets BIGINT NOT NULL CHECK (hand_written_presets IN (0, 1)),
  parts TEXT,
  PRIMARY KEY (tool_id)
);
COMMENT ON TABLE tools IS E'tools are the checking tools a binding names, by their slug.';
COMMENT ON COLUMN tools.tool_id IS E'the tool''s slug';
COMMENT ON COLUMN tools.description IS E'what the tool checks';
COMMENT ON COLUMN tools.hand_written_presets IS E'true: the tool''s presets are written by hand, not rendered';
COMMENT ON COLUMN tools.parts IS E'the parts the tool is for, by slug; none: every project, so no file of it is left out';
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
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_scopes_document_id_fkey' AND conrelid = 'document_scopes'::regclass) THEN
    ALTER TABLE document_scopes ADD CONSTRAINT document_scopes_document_id_fkey FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_scopes_scope_id_fkey' AND conrelid = 'document_scopes'::regclass) THEN
    ALTER TABLE document_scopes ADD CONSTRAINT document_scopes_scope_id_fkey FOREIGN KEY (scope_id) REFERENCES scopes (scope_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_sections_document_id_fkey' AND conrelid = 'document_sections'::regclass) THEN
    ALTER TABLE document_sections ADD CONSTRAINT document_sections_document_id_fkey FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_tags_document_id_fkey' AND conrelid = 'document_tags'::regclass) THEN
    ALTER TABLE document_tags ADD CONSTRAINT document_tags_document_id_fkey FOREIGN KEY (document_id) REFERENCES documents (document_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'document_tags_tag_id_fkey' AND conrelid = 'document_tags'::regclass) THEN
    ALTER TABLE document_tags ADD CONSTRAINT document_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags (tag_id) DEFERRABLE INITIALLY DEFERRED;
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
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rule_aliases_rule_id_fkey' AND conrelid = 'rule_aliases'::regclass) THEN
    ALTER TABLE rule_aliases ADD CONSTRAINT rule_aliases_rule_id_fkey FOREIGN KEY (rule_id) REFERENCES rules (rule_id) DEFERRABLE INITIALLY DEFERRED;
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
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'rulebook_base_allows_other_rulebook_fkey' AND conrelid = 'rulebook_base_allows'::regclass) THEN
    ALTER TABLE rulebook_base_allows ADD CONSTRAINT rulebook_base_allows_other_rulebook_fkey FOREIGN KEY (other_rulebook) REFERENCES rulebook_bases (other_rulebook) DEFERRABLE INITIALLY DEFERRED;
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
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'tested_tools_tool_id_fkey' AND conrelid = 'tested_tools'::regclass) THEN
    ALTER TABLE tested_tools ADD CONSTRAINT tested_tools_tool_id_fkey FOREIGN KEY (tool_id) REFERENCES tools (tool_id) DEFERRABLE INITIALLY DEFERRED;
  END IF;
END $$;
