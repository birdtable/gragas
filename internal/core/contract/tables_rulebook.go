package contract

import (
	"github.com/birdtable/go-sql/ddl"

	"github.com/birdtable/gragas/internal/model"
)

// The rulebook's own facts as tables: who it is, who owns it, what it extends
// and imports, and what it was tested on.

// rulebook is the one row that says who the rulebook is and how it is laid out
// in files.
func rulebook() ddl.Table {
	one := "1"
	kinds := make([]string, 0, 5)
	for _, k := range model.IdentityKinds() {
		kinds = append(kinds, string(k))
	}
	contributions := make([]string, 0, 3)
	for _, c := range model.Contributions() {
		contributions = append(contributions, string(c))
	}
	proofs := make([]string, 0, 2)
	for _, p := range model.ProofLevels() {
		proofs = append(proofs, string(p))
	}
	return ddl.Table{
		Name:    "rulebook",
		Comment: "rulebook is the one row that says who the rulebook is and how it is laid out in files.",
		Columns: []ddl.Column{
			{Name: "only_row", Type: ddl.Integer, Default: &one, Check: "only_row = 1", Comment: "1: there is one row"},
			{Name: "rule_file_dimensions", Type: ddl.List, Comment: "the dimensions whose tag names a rule's folder and file, in order"},
			{Name: "contract", Type: ddl.Integer, Check: "contract >= 1", Comment: "the contract version the files hold"},
			required("language", "the authoritative language, a tag such as en"),
			oneOf("kind", "what the rulebook is", kinds...),
			required("name", "the rulebook's own name"),
			required("version", "the release the files are"),
			optional("min_engine", "the oldest engine that reads the release"),
			optional("docs_url", "the base of the published pages, display only"),
			optional("explorer_url", "the base of the explorer's pages, display only"),
			optional("docs_profile", "the docs profile taken when none is asked for"),
			{Name: "statement_words", Type: ddl.Integer, Check: "statement_words >= 0", Comment: "the most words a statement has, 0 for the engine's own"},
			{Name: "reasoning_words", Type: ddl.Integer, Check: "reasoning_words >= 0", Comment: "the most words a rule's reasoning has, 0 for the engine's own"},
			oneOf("contribution", "how it takes changes from others", contributions...),
			{Name: "checker_second_reviewer", Type: ddl.Bool, Comment: "true: checker code needs a second reviewer"},
			optionalOf("checker_proof", "the level checker code is asked to reach", proofs...),
			{Name: "decision_required", Type: ddl.Bool, Comment: "true: a change of a rule names a decision"},
			{Name: "trial_releases", Type: ddl.Integer, Check: "trial_releases >= 1", Comment: "the releases a rule is on trial for"},
			{Name: "review_days", Type: ddl.Integer, Check: "review_days >= 1", Comment: "the days between reviews of a rule"},
			{Name: "presets_in_tree", Type: ddl.Bool, Nullable: true, Comment: "false: the release makes the generated presets and none lies in the tree; left out or true: they lie in the tree"},
			{Name: "private", Type: ddl.Bool, Nullable: true, Comment: "true: the rules' texts are built into no project whose pin does not say private"},
			setting(model.SettingSizeGuard, "the size guard of an answer, in tokens; left out: gragas's own"),
			setting(model.SettingCopyThreshold, "the rows of a rulebook from which the store keeps a copy of it; left out: gragas's own"),
			setting("agents_max_file_bytes", "the most bytes of the agent index and of each rule file for agents; left out: gragas's own"),
			setting("review_max_file_bytes", "the most bytes of each file written for a reviewer; left out: gragas's own"),
			{Name: "require", Type: ddl.List, Nullable: true, Comment: "the fields every line of a project that touches a rule of this rulebook must hold: reason, owner, approved_by, review_by; left out: none"},
			{Name: "lock", Type: ddl.List, Nullable: true, Comment: "the locked rules, each a rule's id or subject:<name>, which a project takes as they are; left out: none"},
			required("licence_rules", "the licence of the rules"),
			optional("licence_checker_code", "the licence of the checker code"),
			optional("licence_presets", "the licence of the presets"),
		},
		PrimaryKey: []string{"only_row"},
	}
}

// setting is a column by which a rulebook sets a value over gragas's own for
// the projects it judges.
func setting(name, comment string) ddl.Column {
	return ddl.Column{Name: name, Type: ddl.Integer, Nullable: true, Check: name + " >= 1", Comment: comment}
}

// rulebookOwners are who owns the rulebook.
func rulebookOwners() ddl.Table {
	return ddl.Table{
		Name:    "rulebook_owners",
		Comment: "rulebook_owners are who owns the rulebook.",
		Columns: []ddl.Column{
			required("owner_id", "the owner's name"),
			{Name: "checker_publishers", Type: ddl.Bool, Comment: "true: the owner may publish checker code"},
		},
		PrimaryKey: []string{"owner_id"},
	}
}

// rulebookAllows are the lines that open a locked rule for one project.
func rulebookAllows() ddl.Table {
	return ddl.Table{
		Name:    "rulebook_allows",
		Comment: "rulebook_allows are the lines of allow, each of which opens one locked rule for one project until a day.",
		Columns: []ddl.Column{
			required("rule_id", "the locked rule it opens"),
			required("project", "the name in the pin of the project it opens the rule for"),
			required("reason", "why"),
			required("until_day", "the last day it holds, YYYY-MM-DD"),
			optional("owner", "who answers for it"),
			optional("approved_by", "who agreed to it, a recorded name that nothing verifies"),
			optional("review_by", "the day to look at it again, YYYY-MM-DD"),
		},
		PrimaryKey: []string{"rule_id", "project"},
	}
}

// rulebookBase is the release the rulebook is built on, at most one row.
func rulebookBase() ddl.Table {
	one := "1"
	return ddl.Table{
		Name:    "rulebook_base",
		Comment: "rulebook_base is the release the rulebook is built on, at most one row.",
		Columns: []ddl.Column{
			{Name: "only_row", Type: ddl.Integer, Default: &one, Check: "only_row = 1", Comment: "1: there is one row"},
			required("other_rulebook", "the base"),
			required("version", "the release of it that is read"),
			optional("source", "where it is fetched from"),
			optional("fingerprint", "the hash of its files, empty until a person writes it"),
			{Name: "publishers", Type: ddl.List, Comment: "the publishers of its checker code said yes to"},
		},
		PrimaryKey: []string{"only_row"},
	}
}

// rulebookBases are the layers below a release made on a base.
func rulebookBases() ddl.Table {
	return ddl.Table{
		Name:    "rulebook_bases",
		Comment: "rulebook_bases are the layers below a release made on a base, one row each.",
		Columns: []ddl.Column{
			required("other_rulebook", "the layer"),
			required("version", "the release of it that was built on"),
			required("fingerprint", "the hash of its files"),
			{Name: "lock", Type: ddl.List, Nullable: true, Comment: "the rules it locks, each by its id; left out: none"},
			{Name: "require", Type: ddl.List, Nullable: true, Comment: "the fields it asks of every line of a project that touches one of its rules; left out: none"},
			{Name: "require_rules", Type: ddl.List, Nullable: true, Comment: "the rules of its release, which are those it asks the fields of"},
		},
		PrimaryKey: []string{"other_rulebook"},
	}
}

// rulebookBaseAllows are the lines of allow of the layers below a release made
// on a base.
func rulebookBaseAllows() ddl.Table {
	return ddl.Table{
		Name:    "rulebook_base_allows",
		Comment: "rulebook_base_allows are the lines of allow of the layers below a release made on a base, each of which opens one lock of its own layer for one project until a day.",
		Columns: []ddl.Column{
			required("other_rulebook", "the layer that wrote it"),
			required("rule_id", "the rule that layer locks and it opens"),
			required("project", "the name in the pin of the project it opens the rule for"),
			required("reason", "why"),
			required("until_day", "the last day it holds, YYYY-MM-DD"),
			optional("owner", "who answers for it"),
			optional("approved_by", "who agreed to it, a recorded name that nothing verifies"),
			optional("review_by", "the day to look at it again, YYYY-MM-DD"),
		},
		PrimaryKey:  []string{"other_rulebook", "rule_id", "project"},
		ForeignKeys: []ddl.ForeignKey{refer("rulebook_bases", "other_rulebook")},
	}
}

// testedTools are the tools, and their versions, the rulebook was tested on.
func testedTools() ddl.Table {
	return ddl.Table{
		Name:    "tested_tools",
		Comment: "tested_tools are the tools, and their versions, the rulebook was tested on.",
		Columns: []ddl.Column{
			required("tool_id", "the tool"),
			required("version", "the version it was tested at"),
		},
		PrimaryKey:  []string{"tool_id"},
		ForeignKeys: []ddl.ForeignKey{refer("tools", "tool_id")},
	}
}

// testedPlugins are the plugins, and their versions, the rulebook was tested on.
// The lock_plugins table is a project's lock, which a rulebook has not, so no
// key points at it.
func testedPlugins() ddl.Table {
	return ddl.Table{
		Name:    "tested_plugins",
		Comment: "tested_plugins are the plugins, and their versions, the rulebook was tested on. The lock_plugins table is a project's lock, so no key points at it.",
		Columns: []ddl.Column{
			required("name", "the plugin"),
			required("version", "the version it was tested at"),
		},
		PrimaryKey: []string{"name"},
	}
}

// testedAdapters are the adapters, and their versions, the rulebook was tested
// on: a plugin that serves a tool. No table here holds plugins, so no key
// points at one.
func testedAdapters() ddl.Table {
	return ddl.Table{
		Name:    "tested_adapters",
		Comment: "tested_adapters are the adapters, and their versions, the rulebook was tested on.",
		Columns: []ddl.Column{
			required("name", "the adapter"),
			required("version", "the version it was tested at"),
		},
		PrimaryKey: []string{"name"},
	}
}
