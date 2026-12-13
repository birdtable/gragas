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
		Name: "rulebook",
		Columns: []ddl.Column{
			{Name: "only_row", Type: ddl.Integer, Default: &one, Check: "only_row = 1"}, // 1: there is one row
			{Name: "rule_file_dimensions", Type: ddl.List},                              // the dimensions whose tag names a rule's folder and file, in order
			{Name: "contract", Type: ddl.Integer, Check: "contract >= 1"},               // the contract version the files hold
			oneOf("kind", kinds...),  // what the rulebook is
			required("name"),         // the rulebook's own name
			required("version"),      // the release the files are
			required("min_engine"),   // the oldest engine that reads the release
			optional("docs_url"),     // the base of the published pages, display only
			optional("explorer_url"), // the base of the explorer's pages, display only
			{Name: "statement_words", Type: ddl.Integer, Check: "statement_words >= 0"}, // the most words a statement has, 0 for the engine's own
			{Name: "reasoning_words", Type: ddl.Integer, Check: "reasoning_words >= 0"}, // the most words a rule's reasoning has, 0 for the engine's own
			oneOf("contribution", contributions...),                                     // how it takes changes from others
			{Name: "checker_second_reviewer", Type: ddl.Bool},                           // true: checker code needs a second reviewer
			oneOf("checker_proof", proofs...),                                           // the level checker code is asked to reach
			{Name: "decision_required", Type: ddl.Bool},                                 // true: a change of a rule names a decision
			{Name: "trial_releases", Type: ddl.Integer, Check: "trial_releases >= 0"},   // the releases a rule is on trial for
			{Name: "review_days", Type: ddl.Integer, Check: "review_days >= 0"},         // the days between reviews of a rule
			required("licence_rules"),                                                   // the licence of the rules
			required("licence_checker_code"),                                            // the licence of the checker code
			required("licence_presets"),                                                 // the licence of the presets
		},
		PrimaryKey: []string{"only_row"},
	}
}

// rulebookOwners are who owns the rulebook.
func rulebookOwners() ddl.Table {
	return ddl.Table{
		Name: "rulebook_owners",
		Columns: []ddl.Column{
			required("owner_id"),                         // the owner's name
			{Name: "checker_publishers", Type: ddl.Bool}, // true: the owner may publish checker code
		},
		PrimaryKey: []string{"owner_id"},
	}
}

// refersTo is the columns a rulebook the rulebook extends or imports is held by.
func refersTo() []ddl.Column {
	return []ddl.Column{
		required("other_rulebook"), // the rulebook it extends or imports
		required("version"),        // the release of it that is read
		optional("source"),         // where it is fetched from
		required("content_hash"),   // the hash of its files
	}
}

// rulebookExtends is the rulebook the rulebook extends, at most one row.
func rulebookExtends() ddl.Table {
	return ddl.Table{
		Name:       "rulebook_extends",
		Columns:    refersTo(),
		PrimaryKey: []string{"other_rulebook"},
	}
}

// rulebookImports are the rulebooks the rulebook imports, each with the tags it
// takes, written dimension:name.
func rulebookImports() ddl.Table {
	return ddl.Table{
		Name:       "rulebook_imports",
		Columns:    append(refersTo(), ddl.Column{Name: "takes", Type: ddl.List}), // the tags it takes, each dimension:name, [] for all
		PrimaryKey: []string{"other_rulebook"},
	}
}

// testedTools are the tools, and their versions, the rulebook was tested on.
func testedTools() ddl.Table {
	return ddl.Table{
		Name: "tested_tools",
		Columns: []ddl.Column{
			required("tool_id"), // the tool
			required("version"), // the version it was tested at
		},
		PrimaryKey:  []string{"tool_id"},
		ForeignKeys: []ddl.ForeignKey{refer("tools", "tool_id")},
	}
}

// testedPlugins are the plugins, and their versions, the rulebook was tested on.
// The plugin lock's table is not published yet, so no key points at it.
func testedPlugins() ddl.Table {
	return ddl.Table{
		Name: "tested_plugins",
		Columns: []ddl.Column{
			required("name"),    // the plugin
			required("version"), // the version it was tested at
		},
		PrimaryKey: []string{"name"},
	}
}
