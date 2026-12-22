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
	return []ddl.Table{packages(), files(), fileTags(), packageTags()}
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
