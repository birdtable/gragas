package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleFileOfABaseAsAReleaseWritesIt: a rule left out is gone, a changed
// value and a level are written in, and each line says where its rule was
// written. Planted failure: a line of the base is copied as it stands.
func TestARuleFileOfABaseAsAReleaseWritesIt(t *testing.T) {
	t.Parallel()
	data := []byte(`{"id":"go.a","statement":"a","bindings":[{"tool":"gl","entry":"max","value":10},{"tool":"gl","entry":"max","value":3,"severity":"off"}]}
{"id":"go.b","statement":"b"}
{"id":"go.c","statement":"c","from":"root"}
`)
	kept := []model.Rule{{ID: "go.a", Level: model.LoudWarn}, {ID: "go.c"}}
	diffs := []project.BaseDifference{{Rule: "go.a", Kind: project.DiffValue, Tool: "gl", Key: "max", Is: 7}}
	got, err := overBaseLines("language/go/rules/errors.jsonl", data, "acme", kept, diffs)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"go.a","statement":"a","bindings":[{"tool":"gl","target":"","entry":"max","value":7,"severity":"","rung":0,"run_point":""},{"tool":"gl","target":"","entry":"max","value":3,"severity":"off","rung":0,"run_point":""}],"from":"acme","level":"warn"}
{"id":"go.c","statement":"c","from":"root"}
`
	if string(got) != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
	if err := ownOverBase([]model.Rule{{ID: "go.b"}}, []model.Rule{{ID: "go.b"}}); err == nil {
		t.Error("an own rule under a base's id is taken")
	}
}
