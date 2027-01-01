package coreapi

import (
	"testing"
	"testing/fstest"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestOnlyThePrintedLineOfTheRowsOwnConfigRunsIt: the CI holds the line for one
// config, and that config alone is run by it, not another name of the tool's in
// the folder; a config name that is a path counts like any other.
func TestOnlyThePrintedLineOfTheRowsOwnConfigRunsIt(t *testing.T) {
	t.Parallel()
	each := "{tool} -p {config}"
	m := modelplugin.Tool{
		Tool:   "standin",
		Config: &modelplugin.ToolConfig{Files: []string{"one.yml", "two.yml", ".config/standin.yml"}},
		Wiring: &modelplugin.Wiring{RunLineConfig: &each},
	}
	k := packageLines{words: ShippedWords().read, places: []string{".github/workflows/*.yml"}}
	for name, c := range map[string]struct {
		held, asked string
		runs        bool
	}{
		"the row's own file":         {held: "a/one.yml", asked: "a/one.yml", runs: true},
		"another name in the folder": {held: "a/two.yml", asked: "a/one.yml"},
		"a name that is a path":      {held: "a/.config/standin.yml", asked: "a/.config/standin.yml", runs: true},
		"a file that is not there":   {held: "b/one.yml", asked: "b/one.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := fstest.MapFS{"a/one.yml": {}, "a/two.yml": {}, "a/.config/standin.yml": {}, ".github/workflows/ci.yml": {Data: []byte(
				"on: push\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: standin -p " + c.held + "\n")}}
			if got := k.runs(m, repo, "", c.asked); got != c.runs {
				t.Errorf("the line for %s runs %s: %t, want %t", c.held, c.asked, got, c.runs)
			}
		})
	}
}
