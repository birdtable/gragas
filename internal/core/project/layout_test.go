package project

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestALayoutFileIsReadWholeOrRefused(t *testing.T) {
	t.Parallel()
	const set = `{"holds":["a"],"in":"svc/*","rule":"r.one"}`
	got, err := ParseLayout("layout.json", []byte(`{"format":1,"sets":[`+set+`]}`+"\n"))
	if err != nil || len(got.Sets) != 1 || got.Sets[0].Rule != "r.one" || got.Sets[0].Only {
		t.Fatalf("a whole file: %v %+v", err, got)
	}
	for claim, tc := range map[string]struct{ file, says string }{
		"an unknown member of a set is named": {file: `{"format":1,"sets":[{"beside":"x","holds":["a"],"in":"a","rule":"r.one"}]}`, says: "beside"},
		"an unknown member of the file":       {file: `{"format":1,"more":1,"sets":[]}`, says: "more"},
		"a set with no rule":                  {file: `{"format":1,"sets":[{"holds":["a"],"in":"a"}]}`, says: "rule"},
		"a file with no sets":                 {file: `{"format":1}`, says: "has no sets"},
		"a newer format":                      {file: `{"format":2,"sets":[]}`, says: "2"},
	} {
		if _, err := ParseLayout("layout.json", []byte(tc.file+"\n")); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v", claim, err)
		}
	}
}

// FuzzBoundSets: the value of a layout binding, however it is written, is read
// as sets that name no rule, or refused with none.
func FuzzBoundSets(f *testing.F) {
	for _, doc := range []string{
		`[{"holds":["a"],"in":"svc/*"}]`, `[{"holds":["a"],"in":"a","rule":"r.one"}]`, `[{"in":1}]`, `{}`, `[]`, `null`, `[null]`,
	} {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var value any
		if json.Unmarshal(data, &value) != nil {
			return
		}
		sets, err := BoundSets(value)
		if err != nil && sets != nil {
			t.Fatalf("BoundSets(%q) = %+v, %v; a refusal has no sets", data, sets, err)
		}
		for _, s := range sets {
			if s.Rule != "" {
				t.Fatalf("BoundSets(%q) takes a set that names the rule %q", data, s.Rule)
			}
		}
	})
}
