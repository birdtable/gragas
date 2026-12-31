package plugin

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheApprovalScreenShowsTheLineForTheSecondFile: the screen of an approval
// holds the line --json holds, and neither holds any for a plugin that gives
// none.
// Risk: a person approves on the screen less than a script is shown.
func TestTheApprovalScreenShowsTheLineForTheSecondFile(t *testing.T) {
	t.Parallel()
	// the member --json writes, left out where the plugin gives no line
	field, _ := reflect.TypeFor[model.PluginApproval]().FieldByName("RunLineShown")
	if got := field.Tag.Get("json"); got != "run_line_shown,omitempty" {
		t.Errorf("--json writes the line as %q", got)
	}
	for name, line := range map[string]string{"gives one": "lint --config {shown}", "gives none": ""} {
		a := model.PluginApproval{Name: "lint", Version: "1.0.0", RunLineShown: line}
		facts, ok := approvalScreen(a)[1].(model.List)
		if !ok {
			t.Fatalf("%s: the second block is not the facts", name)
		}
		shown := slices.Contains(facts.Items, "report line  "+line+" (gragas fills {shown} with the second file's path; printed, never run)")
		held := slices.ContainsFunc(facts.Items, func(f string) bool { return strings.HasPrefix(f, "report line") })
		if shown != (line != "") || held != (line != "") {
			t.Errorf("%s: the screen holds %q", name, facts.Items)
		}
	}
}
