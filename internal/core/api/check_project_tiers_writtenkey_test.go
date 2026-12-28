package coreapi_test

import (
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// cleanOfTiers is a project whose check has no finding that fails.
func cleanOfTiers(t *testing.T) map[string]string {
	t.Helper()
	clean := wired()
	for _, name := range []string{"Taskfile.yml", "go.mod"} {
		data, err := os.ReadFile("testdata/tiers/clean/" + name)
		if err != nil {
			t.Fatal(err)
		}
		clean[name] = string(data)
	}
	clean[wiredPrePush] = "set -e\ntask pre-push\ngragas check\n"
	clean[wiredCI] = ciFile("      - run: " + wiredCILine + "\n      - run: task landing\n")
	return clean
}

// TestAWholeCheckFailsOnATaskfileWithAKeyByAlias: a project with no finding
// that fails gets one, at the key's line, when its Taskfile writes that key as
// an alias. Risk: a Taskfile that can't be judged passes the tier.
func TestAWholeCheckFailsOnATaskfileWithAKeyByAlias(t *testing.T) {
	t.Parallel()
	clean := cleanOfTiers(t)
	clean["Taskfile.yml"] = "x-name: &x other\n" + clean["Taskfile.yml"]
	for key, fails := range map[string]bool{"other": false, "*x ": true} {
		files := maps.Clone(clean)
		files["Taskfile.yml"] += "  " + key + ":\n    cmds: ['true']\n"
		got := heldUnderParts(t, []string{"gates", "go"}, files, nil)
		failing := slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool { return !f.Fails() })
		if !fails && len(failing) != 0 {
			t.Errorf("the key %q: the project has findings that fail: %+v", key, failing)
		}
		if fails && (len(failing) != 1 || failing[0].Kind != model.GateTierContract) {
			t.Errorf("the key %q: failing findings = %+v, want the Taskfile's", key, failing)
		}
	}
}
