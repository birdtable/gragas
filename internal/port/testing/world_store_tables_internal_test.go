package porttest

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// FuzzTheTablesOfTheFake: the fake reads any bytes of a table file to its end or
// refuses them, and what it reads it can answer the load's queries from.
func FuzzTheTablesOfTheFake(f *testing.F) {
	for _, seed := range []string{
		"", "null", "{}", "[]", "{\"a\":1,\"a\":2}", "{\"a\":1}\n{\"a\":", "{}{}",
		"{\"id\":\"a.b.1\",\"scopes\":[\"x\"],\"tags\":[null],\"reasoning\":{},\"relations\":{\"extends\":[1]}}",
		"{\"id\":1,\"sources\":[{}],\"exemptions\":[{}],\"pairs\":[{}],\"bindings\":[{\"value\":{\"a\":[1.5]}}]}",
		"{\"owners\":[{\"owner\":\"x\"}],\"imports\":{},\"extends\":[null]}",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		for _, name := range []string{rulebookFile, ruleLinesFile, "checkers.jsonl"} {
			rows := fileRows{}
			if err := rows.read(model.StoreFile{Name: name, Data: data}); err != nil {
				continue
			}
			for _, q := range tableQueries() {
				if _, err := json.Marshal(q.rows(rows).Rows); err != nil {
					t.Fatalf("%s of %q gives rows that are no JSON: %v", name, data, err)
				}
			}
		}
	})
}
