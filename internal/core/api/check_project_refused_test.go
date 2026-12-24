package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// refusedSaid is how the refusal of a plugin the release ships begins.
const refusedSaid = "the plugin the release ships at plugins/"

// shippedAs is the shape of a release that ships, in the folder of tool at
// 1.0.0, a manifest that is of another tool, named is.
func shippedAs(tool, is string) releaseShape {
	folder := "plugins/" + tool + "/1.0.0/"
	return releaseShape{beside: map[string]string{
		folder + "plugin.json": strings.ReplaceAll(string(listManifest(tool, "1.0.0")), `"standin"`, `"`+is+`"`),
		folder + "plugin.wasm": string(listWasm()),
	}}
}

// refusals are the rows of got that say a plugin of the release is refused.
func refusals(got model.ProjectCheck) []model.NotChecked {
	var out []model.NotChecked
	for _, r := range got.NotChecked {
		if strings.HasPrefix(r.Msg, refusedSaid) {
			out = append(out, r)
		}
	}
	return out
}

// TestCheckSaysWhyAPluginOfTheReleaseIsRefused: where a rule is bound to the
// tool and no plugin of it is installed, the refusal is one row that names no
// tool, beside the row that ends the run not ready. A plugin no rule asks for
// is not said.
//
// Risk: check ends not ready and names a cause that is not the one.
func TestCheckSaysWhyAPluginOfTheReleaseIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		folder string
		want   []model.NotChecked
	}{
		"a rule is bound to the tool": {folder: "golangci-lint", want: []model.NotChecked{
			{Msg: refusedSaid + "golangci-lint/1.0.0 is refused: its manifest is of other-lint 1.0.0"}}},
		"no rule is bound to the tool": {folder: "helper"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := linterPinned(t, "go", map[string]string{"go.mod": "module x\n"}, false, shippedAs(c.folder, "other-lint"))
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if said := refusals(got); !slices.Equal(said, c.want) {
				t.Errorf("said %+v, want %+v", said, c.want)
			}
			held := slices.ContainsFunc(got.Unjudged(), func(r model.NotChecked) bool { return r.Tool == "golangci-lint" })
			if !held || got.Word() != model.NotReady {
				t.Errorf("want the run not ready for golangci-lint, ends %s: %+v", got.Word(), got.NotChecked)
			}
		})
	}
}

// TestCheckSaysNoRefusalOfAToolWhosePluginIsInstalled: the installed plugin
// answers for its tool, whatever the release ships.
//
// Risk: check says a plugin is refused that this project does not run.
func TestCheckSaysNoRefusalOfAToolWhosePluginIsInstalled(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "go", map[string]string{"go.mod": "module x\n"}, false, shippedAs("golangci-lint", "other-lint"))
	servedBy(w.World, l.Root, "golangci-lint", "1.0.0", "golangci-lint")
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if said := refusals(got); len(said) != 0 {
		t.Errorf("said %+v, want none", said)
	}
}

// TestCheckAndStatusSayARefusedPluginInTheSameWords: status says it did not
// count, and why, and the why is check's own row.
//
// Risk: one project is told two causes.
func TestCheckAndStatusSayARefusedPluginInTheSameWords(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "go", map[string]string{"go.mod": "module x\n"}, false, shippedAs("golangci-lint", "other-lint"))
	checked, _, lines, err := coreapi.CheckAndStatusLeft(t.Context(), w.Ports(), l, a)
	if err != nil {
		t.Fatal(err)
	}
	said := refusals(checked)
	if len(said) != 1 || len(lines) != 1 {
		t.Fatalf("check says %+v and status %q, want one of each", said, lines)
	}
	if want := "the rules nothing checks were not counted: " + said[0].Msg; lines[0] != want {
		t.Errorf("status says %q, want %q", lines[0], want)
	}
}

// TestAListedNameInARefusedPluginIsNotSaid: what the refusal quotes of the
// release's manifest is hidden like every other row's.
//
// Risk: a name on the private list is printed.
func TestAListedNameInARefusedPluginIsNotSaid(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "go", map[string]string{"go.mod": "module x\n"}, false, shippedAs("golangci-lint", madeUpName))
	w.SeedOutside("/names", madeUpName+"\n")
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	said := refusals(got)
	if len(said) != 1 || strings.Contains(said[0].Msg, madeUpName) || !strings.Contains(said[0].Msg, "its manifest is of ") {
		t.Errorf("said %+v, want the refusal with the name hidden", said)
	}
}
