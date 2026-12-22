package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Risk: a packaging that writes another packaging's files, or a plugin's name
// that is taken for a folder to write.
func TestExplorerWritesEachPackagingAndNoPlugin(t *testing.T) {
	t.Parallel()
	dir, env := docsBook(t), ruleEnv(t)
	for packaging, want := range map[string][2]string{
		"element": {"gragas-element.js rows.json", "index.html"},
		"iframe":  {"index.html explorer.js rows.json", "gragas-element.js"},
	} {
		ends(t, packaging, fixedClockRun(t, dir, "200", "explorer", "--packaging", packaging, "--out", packaging), 0, "done")
		got := tree(t, filepath.Join(dir, packaging))
		for name := range strings.FieldsSeq(want[0]) {
			if _, ok := got[name]; !ok {
				t.Errorf("%s writes no %s: %v", packaging, name, got)
			}
		}
		if _, ok := got[want[1]]; ok {
			t.Errorf("%s writes %s", packaging, want[1])
		}
	}
	for _, plugin := range []string{"plugin-docs", "plugin-portal"} {
		ends(t, plugin, run(t, dir, env, "explorer", "--packaging", plugin, "--out", plugin), 2, "usage", "--packaging element writes the data")
		if _, err := os.Stat(filepath.Join(dir, plugin)); !os.IsNotExist(err) {
			t.Errorf("%s: a folder was made: %v", plugin, err)
		}
	}
}
