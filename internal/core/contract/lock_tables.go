package contract

import "github.com/birdtable/go-sql/ddl"

// The tables of a project's lock (D18), declared beside the rulebook's so the
// store adapter is handed one list and the files are named once: the lock of a
// project is these four tables, each a .jsonl file, and the record the core
// reads is model.LockRecord. There is no column for a digest of the bundle: the
// release is held by the digest of each of its rule files.

// locks is the one row that says which release the project resolved to.
func locks() ddl.Table {
	one := "1"
	return ddl.Table{
		Name: "lock",
		Columns: []ddl.Column{
			{Name: "only_row", Type: ddl.Integer, Default: &one, Check: "only_row = 1"}, // 1: there is one row
			required("release"),     // the rulebook's short name
			required("version"),     // the release, a semantic version with no v
			required("fingerprint"), // the fingerprint of the release's signing key
		},
		PrimaryKey: []string{"only_row"},
	}
}

// lockFiles is the digest of each rule file of the release, by path.
func lockFiles() ddl.Table {
	return digested("lock_files")
}

// lockTools is the digest of each tool file installed for the release, by path.
func lockTools() ddl.Table {
	return digested("lock_tools")
}

// digested is a table of files held by digest, one row a path.
func digested(name string) ddl.Table {
	return ddl.Table{
		Name: name,
		Columns: []ddl.Column{
			required("path"),   // the file's slash-separated path
			required("digest"), // the file's digest
		},
		PrimaryKey: []string{"path"},
	}
}

// lockPlugins are the plugin entries the release resolved, by name.
func lockPlugins() ddl.Table {
	return ddl.Table{
		Name: "lock_plugins",
		Columns: []ddl.Column{
			required("name"),    // the plugin's name
			required("version"), // the plugin's version, a semantic version with no v
			required("digest"),  // the digest of the plugin's module
		},
		PrimaryKey: []string{"name"},
	}
}
