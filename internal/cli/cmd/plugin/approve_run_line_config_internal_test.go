package plugin

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheApprovalScreenShowsThePackageLine: the screen of an approval holds the
// line --json holds, and neither holds any for a plugin that gives none.
// Risk: a person approves on the screen less than a script is shown.
func TestTheApprovalScreenShowsThePackageLine(t *testing.T) {
	t.Parallel()
	// the member --json writes, left out where the plugin gives no line
	field, _ := reflect.TypeFor[model.PluginApproval]().FieldByName("RunLineConfig")
	if got := field.Tag.Get("json"); got != "run_line_config,omitempty" {
		t.Errorf("--json writes the line as %q", got)
	}
	for name, line := range map[string]string{"gives one": "lint -p {config}", "gives none": ""} {
		a := model.PluginApproval{Name: "lint", Version: "1.0.0", RunLineConfig: line}
		facts, ok := approvalScreen(a)[1].(model.List)
		if !ok {
			t.Fatalf("%s: the second block is not the facts", name)
		}
		shown := slices.Contains(facts.Items, "package line "+line+" (gragas fills {config} with each package's config; printed, never run)")
		held := slices.ContainsFunc(facts.Items, func(f string) bool { return strings.HasPrefix(f, "package line") })
		if shown != (line != "") || held != (line != "") {
			t.Errorf("%s: the screen holds %q", name, facts.Items)
		}
	}
}
