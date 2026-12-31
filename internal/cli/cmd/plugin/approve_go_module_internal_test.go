package plugin

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheApprovalScreenShowsGoModuleInTheWordsOfJSON: the screen of an approval
// holds the words --json holds for go_module, and neither holds any for a
// plugin that does not say so.
// Risk: a person approves on the screen less than a script is shown.
func TestTheApprovalScreenShowsGoModuleInTheWordsOfJSON(t *testing.T) {
	t.Parallel()
	// --json writes the approval as its tags say
	field, ok := reflect.TypeFor[model.PluginApproval]().FieldByName("GoModule")
	if !ok || field.Tag.Get("json") != "go_module,omitempty" {
		t.Errorf("--json holds go_module under %q", field.Tag.Get("json"))
	}
	for name, words := range map[string]string{"says so": "needed, as the plugin says", "does not": ""} {
		a := model.PluginApproval{Name: "lint", Version: "1.0.0", GoModule: words}
		facts, ok := approvalScreen(a)[1].(model.List)
		if !ok {
			t.Fatalf("%s: the second block is not the facts", name)
		}
		shown := slices.Contains(facts.Items, "go module    "+words)
		held := slices.ContainsFunc(facts.Items, func(f string) bool { return strings.HasPrefix(f, "go module") })
		if shown != (words != "") || held != (words != "") {
			t.Errorf("%s: the screen holds %q", name, facts.Items)
		}
	}
}
