package plugin_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestApproveOfAHarnessShowsWhereItWritesAndTheLineItWillAskFor: no tool and
// no grant are drawn, and the hook's line is, before the yes.
func TestApproveOfAHarnessShowsWhereItWritesAndTheLineItWillAskFor(t *testing.T) {
	t.Parallel()
	s := &session{shown: model.PluginApproval{
		Name: "fixture", Version: "1.0.0", Digest: dig, GrantsDigest: dig,
		Harness: &model.PluginHarness{Folder: ".harness/rules", Index: "INDEX.md", FilePattern: &model.PluginFilePattern{Field: "paths", Form: "list"}, Hook: &model.PluginHook{
			File: ".harness/settings.json", Event: "BeforeEdit", Matcher: "Edit|Write",
			Argv: []string{"gragas", "query", "{query}", "--hook"},
		}},
	}}
	run(t, s, "approve", "fixture")
	screen := fmt.Sprint(s.ending.Lead)
	for _, want := range []string{"fixture@1.0.0", string(dig), "none: a harness plugin runs no program", ".harness/rules", "INDEX.md", "the field paths, as a list",
		"it will ask you to add this line to .harness/settings.json", "BeforeEdit", "Edit|Write", "gragas query {query} --hook"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the screen lacks %q: %s", want, screen)
		}
	}
	for _, not := range []string{"tool ", "grant"} {
		if strings.Contains(screen, not) {
			t.Errorf("the screen of a harness draws %q: %s", not, screen)
		}
	}
}
