package coreapi_test

import (
	"reflect"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestWaivePrintsEachToolsOwnSuppression: for each entry the waived rule
// binds, once, waive prints the comment the tool's plugin gives, with the
// entry and the waiver's id filled in and a character the screen does not
// show as written escaped; a tool whose plugin gives none, or with no plugin
// here, is told to write it by hand. Nothing is written but the waivers file.
func TestWaivePrintsEachToolsOwnSuppression(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	st := w.PluginsOf()
	commented := wiringPlugin("lint-a", nil)
	commented.Facts.Waive = &plugin.Waive{Comment: "// lint-a-disable-next-line {entry} -- gragas waiver {waiver}"}
	st.Install(string(root), model.PluginRef{Name: "lint-a", Version: "1.0.0"}, commented)
	g := project.Waived{
		Waiver: model.Waiver{ID: "w-3", Rule: "go.errors.1"},
		Bindings: []model.Binding{
			{Tool: "lint-a", Key: "no-unused\x1b[2J"},
			{Tool: "lint-a", Key: "no-unused\x1b[2J"},
			{Tool: "bare", Key: "unused"},
			{Tool: "absent", Key: "errcheck"},
		},
	}
	got, err := coreapi.SuppressionLines(t.Context(), w.Ports().Plugins, root, g)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`lint-a: // lint-a-disable-next-line no-unused\x1b[2J -- gragas waiver w-3`,
		"bare: write its own suppression of unused by hand, citing w-3, so a reader finds the waiver (its plugin gives no suppression comment)",
		"absent: write its own suppression of errcheck by hand, citing w-3, so a reader finds the waiver (no plugin on this host for absent)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SuppressionLines =\n%q\nwant\n%q", got, want)
	}
}

// TestWaiveOfARuleThatBindsNothingOpensNoPlugin: a rule with no tool entry
// has no suppression, and no plugin is opened for it.
func TestWaiveOfARuleThatBindsNothingOpensNoPlugin(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	watched := wiringPlugin("watched", nil)
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "watched", Version: "1.0.0"}, watched)
	got, err := coreapi.SuppressionLines(t.Context(), w.Ports().Plugins, root, project.Waived{Waiver: model.Waiver{ID: "w-1", Rule: "review.1"}})
	if err != nil || len(got) != 1 || got[0] != "review.1 binds no tool entry, so there is no suppression to write; cite w-1 where the exception is" {
		t.Errorf("SuppressionLines = %q, %v", got, err)
	}
	if n, _ := watched.Opened(); n != 0 {
		t.Errorf("a plugin was opened %d times for a rule that binds nothing", n)
	}
}

// TestWaivePrintsTheToolsRuleName: {rule} is the entry up to its last
// separator, and two settings of one rule are one line.
func TestWaivePrintsTheToolsRuleName(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	named := wiringPlugin("lint-a", nil)
	sep := ":"
	named.Facts.Waive = &plugin.Waive{Comment: "// off {rule} {waiver}", NameSeparator: &sep}
	named.Facts.Needs = []string{plugin.FeatureWaiveRule}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint-a", Version: "1.0.0"}, named)
	g := project.Waived{
		Waiver: model.Waiver{ID: "w-3", Rule: "go.errors.1"},
		Bindings: []model.Binding{
			{Tool: "lint-a", Key: "revive:exported"},
			{Tool: "lint-a", Key: "revive:var-naming"},
			{Tool: "lint-a", Key: "plain"},
			{Tool: "lint-a", Key: "@scope/a:b:max"},
		},
	}
	got, err := coreapi.SuppressionLines(t.Context(), w.Ports().Plugins, root, g)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"lint-a: // off revive w-3", "lint-a: // off plain w-3", "lint-a: // off @scope/a:b w-3"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SuppressionLines =\n%q\nwant\n%q", got, want)
	}
}

// TestWaivePrintsNoCommentAKeyWouldEnd: a key that holds the end of the
// tool's comment would leave the rest of the line outside it, so it is said
// to be written by hand and no line to paste is printed.
func TestWaivePrintsNoCommentAKeyWouldEnd(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	block := wiringPlugin("lint-a", nil)
	sep := ":"
	block.Facts.Waive = &plugin.Waive{Comment: "/* off {rule} {waiver} */", NameSeparator: &sep}
	block.Facts.Needs = []string{plugin.FeatureWaiveRule}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint-a", Version: "1.0.0"}, block)
	markup := wiringPlugin("lint-b", nil)
	markup.Facts.Waive = &plugin.Waive{Comment: "<!-- off {entry} {waiver} -->"}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint-b", Version: "1.0.0"}, markup)
	got, err := coreapi.SuppressionLines(t.Context(), w.Ports().Plugins, root, project.Waived{
		Waiver: model.Waiver{ID: "w-3", Rule: "go.errors.1"},
		Bindings: []model.Binding{
			{Tool: "lint-a", Key: "x */ run() /*:s"},
			{Tool: "lint-a", Key: "plain:*/"},
			{Tool: "lint-b", Key: "a --> b"},
			{Tool: "lint-b", Key: "a */ b"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	const why = ", citing w-3, so a reader finds the waiver (its key holds the end of the tool's comment)"
	want := []string{
		"lint-a: write its own suppression of x */ run() /*:s by hand" + why,
		"lint-a: /* off plain w-3 */",
		"lint-b: write its own suppression of a --> b by hand" + why,
		"lint-b: <!-- off a */ b w-3 -->",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SuppressionLines =\n%q\nwant\n%q", got, want)
	}
}
