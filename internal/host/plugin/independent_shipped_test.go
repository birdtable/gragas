package plugin_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"slices"
	"testing"
)

// TestTheShippedPluginsMarkTheRoundsNamedHere: a shipped plugin starts to run
// a round side by side only where this list says so.
func TestTheShippedPluginsMarkTheRoundsNamedHere(t *testing.T) {
	t.Parallel()
	// marked is the recorded plan cases under plugins whose plan says its run
	// steps are independent, so a config read runs them side by side. Name a
	// case here when its plugin starts to mark it.
	var marked []string
	plugins := os.DirFS("../../../plugins")
	answers, err := fs.Glob(plugins, "*/*/testdata/cases/*-plan/response.json")
	if err != nil || len(answers) == 0 {
		t.Fatalf("no plan case under plugins: %v", err)
	}
	var got []string
	for _, name := range answers {
		data, err := fs.ReadFile(plugins, name)
		if err != nil {
			t.Fatal(err)
		}
		var a struct {
			OK struct {
				Independent bool `json:"independent"`
			} `json:"ok"`
		}
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if a.OK.Independent {
			got = append(got, path.Dir(name))
		}
	}
	if !slices.Equal(got, marked) {
		t.Errorf("marked plan cases are %q, want %q", got, marked)
	}
}
