package contract

import (
	"fmt"

	"github.com/birdtable/go-sql/ddl"
)

// TableFiles is the file each published table is read from and written to, by
// table name, relative to a rulebook folder. It is declared here, beside the
// tables, so the loader and the writer of the store adapter read one answer
// and no second list of file names is kept. A table's file is its name and
// .jsonl, one row a line, unless a target of the rulebook says otherwise.
func TableFiles() map[string]string {
	out := map[string]string{}
	for _, t := range append(Tables(), LineTables()...) {
		out[t.Name] = t.Name + ".jsonl"
	}
	return out
}

// References are the dangling-reference queries of the published tables, one
// for each foreign key, by ddl.References: DuckDB holds no key, so the store
// adapter runs each after a load, as a query of the rows that point at nothing.
func References() ([]ddl.Reference, error) {
	refs, err := ddl.References(Tables())
	if err != nil {
		return nil, fmt.Errorf("contract: references of the tables: %w", err)
	}
	return refs, nil
}
