package format

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// TestASchemaFindingKeepsItsLineBehindAHiddenKey: a finding names the line of
// its place where a key on the way is not shown.
func TestASchemaFindingKeepsItsLineBehindAHiddenKey(t *testing.T) {
	t.Parallel()
	v, err := ordered.ParseYAML([]byte("held:\n  plain: 1\n  \"https://bob:zq@example.com/x\":\n    - a\n    - b\n"))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := v.(*ordered.Map)
	for msg, line := range map[string]int{
		"schema at held/" + wordNotShown + "/1: 'b' is not of type 'integer'": 3,
		"schema at held/plain: 1 is not of type 'string'":                     2,
	} {
		if got := lineOf(doc, model.Problem{Msg: msg}); got != line {
			t.Errorf("%s: line %d, want %d", msg, got, line)
		}
	}
}
