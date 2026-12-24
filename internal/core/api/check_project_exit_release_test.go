package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAToolOneUnitKeepsKeepsItsRow: with two units, one of the tool's own
// part and one of another, the tool's rule is still not checked for want of its
// plugin. Planted failure: the unit that has no use of it drops the row for both.
func TestAToolOneUnitKeepsKeepsItsRow(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "go", map[string]string{
		"a.go":                      "x\n",
		"web/.gragas/manifest.json": jsonLine("format: 1\nparts: [base, ts]\n"),
	}, false)
	l.Pin.Tags = model.DeclaredTags([]string{"base", "go", "ts"}, nil)
	a.Files.Manifest = ".gragas/manifest.json"
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, left := toolRows(got, "golangci-lint"); left == 0 || got.Word() != model.NotReady {
		t.Errorf("want the run not ready for the unit that keeps the tool, ends %s: %+v", got.Word(), got.NotChecked)
	}
}

// toolRows counts the rows of tool in got: those that count its rule as one for
// other parts, and every other.
func toolRows(got model.ProjectCheck, tool string) (counted, left int) {
	for _, r := range got.NotChecked {
		if r.Tool != tool && !strings.Contains(r.Msg, tool) {
			continue
		}
		if r.Left != nil && strings.Contains(r.Msg, "is for this project's parts") {
			counted++
		} else {
			left++
		}
	}
	return counted, left
}

// TestAPluginNotApprovedIsNotExcusedByOtherParts: a plugin that is installed
// and not approved stops a project that has nothing of its tool's part, and the
// line to approve it is said. Planted failures: the rule is counted as of other
// parts, or the line is not said.
func TestAPluginNotApprovedIsNotExcusedByOtherParts(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n"}, false)
	servedBy(w.World, l.Root, "golangci-lint", "1.0.0", "golangci-lint").OpenErr = port.ErrNotApproved
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	said := false
	for _, r := range got.NotChecked {
		said = said || strings.Contains(r.Msg, "gragas plugin approve golangci-lint@1.0.0")
	}
	counted, left := toolRows(got, "golangci-lint")
	if !said || counted != 0 || left == 0 || got.Word() != model.NotReady {
		t.Errorf("want the run not ready with the line to approve, ends %s: %+v", got.Word(), got.NotChecked)
	}
}

// TestABrokenPluginOfAnotherToolDropsNoTool: an installed plugin that fails for
// another cause than approval, of a tool no rule is bound to, leaves a tool of
// other parts as it was. Planted failure: its rule is counted all the same.
func TestABrokenPluginOfAnotherToolDropsNoTool(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n"}, false)
	servedBy(w.World, l.Root, "other-lint", "1.0.0", "other-lint").OpenErr = port.ErrDigest
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	counted, left := toolRows(got, "golangci-lint")
	if counted != 0 || left == 0 || got.Word() != model.NotReady {
		t.Errorf("want the run not ready and nothing counted, ends %s: %+v", got.Word(), got.NotChecked)
	}
}

// TestAReadToolWithNoFolderInTheReleaseIsNotOneWithNoPlugin: the release holds
// no plugin of conftest, which has a reader, so its rule stays not checked and
// the run not ready. Planted failure: it is counted as a tool the release holds
// no plugin for.
func TestAReadToolWithNoFolderInTheReleaseIsNotOneWithNoPlugin(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "go", map[string]string{"a.go": "x\n"}, false, releaseShape{bound: "conftest"})
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got.NotChecked {
		if r.Tool == "conftest" && r.Left != nil {
			t.Errorf("counted as left: %+v", r)
		}
	}
	if _, left := toolRows(got, "conftest"); left == 0 || got.Word() != model.NotReady {
		t.Errorf("want the run not ready for conftest, ends %s: %+v", got.Word(), got.NotChecked)
	}
}

// TestAHarnessInTheReleaseNamesNoTool: a release ships a harness plugin beside
// its tools', as real ones do, and a tool of other parts is counted all the
// same. Planted failure: the harness is read as a tool.
func TestAHarnessInTheReleaseNamesNoTool(t *testing.T) {
	t.Parallel()
	const folder = "plugins/helper/1.0.0/"
	w, l, a := linterPinned(t, "ts", map[string]string{"a.ts": "x\n"}, false, releaseShape{beside: map[string]string{
		folder + "plugin.json": string(harnessManifest("helper", "1.0.0")),
		folder + "plugin.wasm": string(listWasm()),
	}})
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if counted, left := toolRows(got, "golangci-lint"); counted != 1 || left != 0 || got.Word() == model.NotReady {
		t.Errorf("want the rule counted and no other row, ends %s: %+v", got.Word(), got.NotChecked)
	}
}
