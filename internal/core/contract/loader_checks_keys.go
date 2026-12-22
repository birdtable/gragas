package contract

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/port"
)

// keyCheckPrefix starts the name of the check of a foreign key.
const keyCheckPrefix = "the key "

// countOpening is how a reference's query opens: it answers a count.
const countOpening = "SELECT count(*) FROM "

// keyChecks are a check of every foreign key of the tables, from References:
// the store is given no foreign key and a load runs only its checks. Each query
// is the reference's own, answering the primary key of each row that names
// nothing where it answers their count. A query that does not open as expected,
// or a table with no primary key, is an error: nothing passes unchecked.
func keyChecks() ([]port.TableCheck, error) {
	refs, err := References()
	if err != nil {
		return nil, err
	}
	tables := Tables()
	out := make([]port.TableCheck, 0, len(refs))
	for _, r := range refs {
		rest, ok := strings.CutPrefix(r.Query, countOpening)
		name, _, _ := strings.Cut(r.Name, "(")
		i := slices.IndexFunc(tables, func(t ddl.Table) bool { return t.Name == name })
		if !ok || i < 0 || len(tables[i].PrimaryKey) == 0 {
			return nil, fmt.Errorf("contract: the query of the key %s cannot be made to answer rows", r.Name)
		}
		id := `c."` + strings.Join(tables[i].PrimaryKey, `", c."`) + `"`
		out = append(out, port.TableCheck{
			Name:    keyCheckPrefix + r.Name + " names a row that is there",
			Comment: "A row that names nothing does not load.",
			Query:   "SELECT " + id + " FROM " + rest,
		})
	}
	return out, nil
}
