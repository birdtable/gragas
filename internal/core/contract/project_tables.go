package contract

import "github.com/birdtable/go-sql/ddl"

// The project's tables, as go-sql ddl.Table values beside the published ones:
// the packages of the project, its files, and the tags each of them has, every
// tag row naming the matcher it came from (a row of tag_matchers) and the
// evidence it read (core/project's Tagged). They are read from the project's
// files, not from a rulebook, so they are no part of Tables and no file of a
// rulebook folder. The views that answer which rules apply read them by these
// names.

// ProjectTables is the tables of the project, in no order: Render sorts them
// by name.
func ProjectTables() []ddl.Table {
	return []ddl.Table{packages(), files(), fileTags(), packageTags(), ruleAnswers(), fileExceptions()}
}

// ProjectTableFiles is the file each project table is written to and read from,
// by table name: its name and .jsonl, one row a line, as TableFiles names the
// published tables'.
func ProjectTableFiles() map[string]string {
	out := map[string]string{}
	for _, t := range ProjectTables() {
		out[t.Name] = t.Name + ".jsonl"
	}
	return out
}

// packages are the folders of the project that hold a manifest.
func packages() ddl.Table {
	return ddl.Table{
		Name:    "packages",
		Comment: "packages are the folders of the project that hold a manifest.",
		Columns: []ddl.Column{
			{Name: "package_id", Type: ddl.Integer, Identity: true, Comment: "the database numbers a package"},
			required("path", "the package's folder, from the project's root; . for the root"),
		},
		PrimaryKey: []string{"package_id"},
	}
}

// files are the files of the project, each in one package.
func files() ddl.Table {
	return ddl.Table{
		Name:    "files",
		Comment: "files are the files of the project, each in one package.",
		Columns: []ddl.Column{
			required("path", "from the project's root, with / between the parts"),
			{Name: "package_id", Type: ddl.Integer, Comment: "the package the file is in"},
		},
		PrimaryKey:  []string{"path"},
		ForeignKeys: []ddl.ForeignKey{refer("packages", "package_id")},
	}
}

// ruleAnswers are what the one apply function says of each rule in each
// package: a rule out of scope there has no row.
func ruleAnswers() ddl.Table {
	return ddl.Table{
		Name:    "rule_answers",
		Comment: "rule_answers are whether each rule applies to each package, one row for a rule and a package; a rule out of scope there has no row.",
		Columns: []ddl.Column{
			{Name: "package_id", Type: ddl.Integer, Comment: "the package answered for"},
			required("rule_id", "the rule"),
			required("verdict", "applies, exempt or undecided"),
			{Name: "reason", Type: ddl.Text, Nullable: true, Comment: "why an exempt rule is lifted, else null"},
		},
		PrimaryKey:  []string{"package_id", "rule_id"},
		ForeignKeys: []ddl.ForeignKey{refer("packages", "package_id"), refer("rules", "rule_id")},
	}
}

// fileExceptions are the files a rule that applies to their package does not
// judge.
func fileExceptions() ddl.Table {
	return ddl.Table{
		Name:    "file_exceptions",
		Comment: "file_exceptions are the files that a rule which applies to their package does not judge, one row for a file and a rule.",
		Columns: []ddl.Column{
			required("path", "the file, from the project's root"),
			required("rule_id", "the rule"),
			required("verdict", "exempt or out_of_scope"),
		},
		PrimaryKey:  []string{"path", "rule_id"},
		ForeignKeys: []ddl.ForeignKey{refer("files", "path"), refer("rules", "rule_id")},
	}
}

// fileTags are the tags of a file, one row a tag: the first path matcher that
// held the file, and the path it read.
func fileTags() ddl.Table {
	return ddl.Table{
		Name:    "file_tags",
		Comment: "file_tags are the tags of a file, one row a tag: the first path matcher that held the file, and the path it read.",
		Columns: []ddl.Column{
			required("path", "the file the tag is of"),
			required("tag_id", "the tag the file has"),
			{Name: "matcher_id", Type: ddl.Integer, Comment: "the tag_matchers row that gave the tag"},
			required("evidence", "what it read: the path"),
		},
		PrimaryKey:  []string{"path", "tag_id"},
		ForeignKeys: []ddl.ForeignKey{refer("files", "path"), refer("tags", "tag_id"), refer("tag_matchers", "matcher_id")},
	}
}

// packageTags are the tags of a package, one row a tag: the first matcher of a
// file present, a dependency or a declaration that held it, and what it read:
// the file's path, the dependency's name and version, or the declared name. A
// part or a kind the project declares has its row with no matcher.
func packageTags() ddl.Table {
	return ddl.Table{
		Name:    "package_tags",
		Comment: "package_tags are the tags of a package, one row a tag: the first matcher of a file present, a dependency or a declaration that held it, and what it read; a declared part or kind needs no matcher.",
		Columns: []ddl.Column{
			{Name: "package_id", Type: ddl.Integer, Comment: "the package the tag is of"},
			required("tag_id", "the tag the package has"),
			{Name: "matcher_id", Type: ddl.Integer, Nullable: true, Comment: "the tag_matchers row that gave the tag, null for a declared part or kind no matcher gave"},
			required("evidence", "what it read: the file's path, the dependency's name and version, or the declared name"),
		},
		PrimaryKey:  []string{"package_id", "tag_id"},
		ForeignKeys: []ddl.ForeignKey{refer("packages", "package_id"), refer("tags", "tag_id"), refer("tag_matchers", "matcher_id")},
	}
}
