package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	nestedPin     = `{"format":1,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n"
	nestedOwnRow  = "x: a project of its own, not checked here"
	oldNestedPin  = `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"
	taskfileGated = "version: '3'\ntasks:\n  gate: {cmds: [echo]}\n"
)

// nestedProject is a project whose root holds the rule, with a folder x that
// declares manifest and has a Taskfile.yml without the gate, and files beside.
func nestedProject(t *testing.T, manifest string, files map[string]string) (projWorld, project.Loaded) {
	t.Helper()
	all := map[string]string{
		".gragas/pin.json":        nestedPin,
		"Taskfile.yml":            taskfileGated,
		"x/.gragas/manifest.json": jsonLine(manifest),
		"x/Taskfile.yml":          taskfileWith,
	}
	maps.Copy(all, files)
	return projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), all, "go")
}

func messages(p model.ProjectCheck) []string {
	var out []string
	for _, n := range p.NotChecked {
		out = append(out, n.Msg)
	}
	return out
}

// Planted failures: a folder with its own pin is held to the outer pin, by its
// manifest or by its config set, or is left out without being named.
func TestCheckProjectLeavesANestedProjectOutAndNamesIt(t *testing.T) {
	t.Parallel()
	for _, manifest := range []string{"format: 1\nparts: [go, ts]\n", "format: 1\nparts: [go]\n"} {
		w, l := nestedProject(t, manifest, map[string]string{"x/.gragas/pin.json": nestedPin})
		got, err := checkIn(t, w, l, packages())
		if err != nil {
			t.Fatal(err)
		}
		if f := ofKind(got, model.GateToolConfig); len(f) != 0 {
			t.Errorf("findings = %+v, want none below x", f)
		}
		if !slices.Contains(messages(got), nestedOwnRow) {
			t.Errorf("not checked = %q, want %q", messages(got), nestedOwnRow)
		}
		if !slices.Equal(got.Nested, []string{"x"}) {
			t.Errorf("nested = %q, want x", got.Nested)
		}
	}
}

// Planted failures: a project in a folder whose pin has the old form is read by
// the outer rules, or nothing says the way out; a format alone makes a folder a
// project.
func TestAFolderWithAPinOfTheOldFormIsAProjectOfItsOwn(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go, ts]\n", map[string]string{"x/.gragas/pin.json": oldNestedPin})
	got, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateToolConfig); len(f) != 0 || !slices.Equal(got.Nested, []string{"x"}) {
		t.Errorf("findings = %+v, nested = %q, want none and x", f, got.Nested)
	}
	said := slices.ContainsFunc(messages(got), func(m string) bool {
		return strings.HasPrefix(m, nestedOwnRow+": its pin has the old form") && strings.Contains(m, project.PinAnew)
	})
	if !said {
		t.Errorf("not checked = %q, want x with the way out", messages(got))
	}

	w, l = nestedProject(t, "format: 1\nparts: [go]\n", map[string]string{"x/.gragas/pin.json": `{"format":1}` + "\n"})
	if got, err = checkIn(t, w, l, packages()); err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateToolConfig); len(f) != 1 || len(got.Nested) != 0 {
		t.Errorf("a format alone: findings = %+v, nested = %q, want x's finding and no project", f, got.Nested)
	}
}

// Planted failure: a folder is left out with no pin of its own.
func TestCheckProjectStillReadsAFolderWithNoNestedPin(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go, ts]\n", nil)
	if _, err := checkIn(t, w, l, packages()); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "x/.gragas/manifest.json") {
		t.Fatalf("err = %v, want not ready naming x's manifest", err)
	}
	w, l = nestedProject(t, "format: 1\nparts: [go]\n", nil)
	got, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateToolConfig); len(f) != 1 || len(got.Nested) != 0 {
		t.Errorf("findings = %+v, nested = %q, want x's finding and no nested project", f, got.Nested)
	}
}

// Planted failures: a pin that is a link or cannot be read hides its folder,
// or the folder is read and nothing says why it is.
func TestCheckProjectReadsAFolderWhoseNestedPinIsNoPin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		link  [2]string
		why   string
	}{
		{"the pin is a link", nil, [2]string{"x/.gragas/pin.json", "../../.gragas/pin.json"}, "link"},
		{"the pin is a link to nothing", nil, [2]string{"x/.gragas/pin.json", "gone.json"}, "x/.gragas/pin.json"},
		{"the pin is not a pin", map[string]string{"x/.gragas/pin.json": "nope\n"}, [2]string{}, "x/.gragas/pin.json"},
		{"the pin is empty", map[string]string{"x/.gragas/pin.json": ""}, [2]string{}, "is empty"},
	}
	for _, c := range cases {
		w, l := nestedProject(t, "format: 1\nparts: [go]\n", c.files)
		a := packages()
		if c.link[0] != "" {
			// The fake's walk lists no link, so git's index names it.
			w.Link(w.root, c.link[0], c.link[1])
			w.SeedRepo(w.root, porttest.Repo{
				Index:      map[string]string{"x/.gragas/manifest.json": "", "x/Taskfile.yml": ""},
				IndexLinks: map[string]string{c.link[0]: c.link[1]},
			})
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
		}
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if f := ofKind(got, model.GateToolConfig); len(f) != 1 || len(got.Nested) != 0 {
			t.Errorf("%s: findings = %+v, nested = %q, want x's finding and no nested project", c.name, f, got.Nested)
		}
		said := slices.ContainsFunc(messages(got), func(m string) bool {
			return strings.HasPrefix(m, "x: ") && strings.Contains(m, c.why) && strings.HasSuffix(m, "so it is checked here")
		})
		if !said {
			t.Errorf("%s: not checked = %q, want a row for x saying %q", c.name, messages(got), c.why)
		}
	}
}

// Planted failure: the manifests an explain index is held to include a nested
// project's.
func TestManifestsLeaveANestedProjectOut(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go]\n", map[string]string{
		"x/.gragas/pin.json":        nestedPin,
		"x/y/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
		"xy/.gragas/manifest.json":  jsonLine("format: 1\nparts: [go]\n"),
	})
	p := w.Ports()
	got, err := project.Manifests(p.Tree, p.FileNames, l, ".gragas/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "xy/.gragas/manifest.json" {
		t.Errorf("manifests = %+v, want xy's alone", got)
	}
}

// Planted failure: a .gragas that is a link to a folder with a good pin makes
// a project of its own, or is passed over with nothing said.
func TestNestedOfRefusesALinkedPinFolder(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{
		".gragas/pin.json": nestedPin, "other/pin.json": nestedPin,
	}, "go")
	w.Link(w.root, "x/.gragas", "../other")
	p := w.Ports()
	got := project.NestedOf(p.Tree, p.FileNames, l, []string{"x/.gragas"})
	if len(got.Projects) != 0 || len(got.Refused) != 1 || got.Refused[0].Path != "x" || !strings.Contains(got.Refused[0].Msg, "link") {
		t.Errorf("nested = %+v, want x refused as a link", got)
	}
}

// Planted failure: the project's own folder of files, holding a pin, is taken
// for a project and its manifest is passed over.
func TestAPinInsideGragasMakesNoProject(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go]\n", map[string]string{
		".gragas/manifest.json":      jsonLine("format: 1\nparts: [go]\n"),
		".gragas/.gragas/pin.json":   nestedPin,
		"x/.gragas/.gragas/pin.json": nestedPin,
	})
	p := w.Ports()
	got, err := project.Manifests(p.Tree, p.FileNames, l, ".gragas/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Errorf("manifests = %+v, want the root's and x's", got)
	}
}

// Planted failure: the nested project, checked from inside, is not held to its
// own pin.
func TestCheckProjectFromANestedProjectHoldsItsOwnPin(t *testing.T) {
	t.Parallel()
	w, l := nestedProject(t, "format: 1\nparts: [go, ts]\n", map[string]string{"x/.gragas/pin.json": nestedPin})
	l.Folder, l.PinPath = "x", "x/.gragas/pin.json"
	if _, err := checkIn(t, w, l, packages()); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "x/.gragas/manifest.json") {
		t.Fatalf("err = %v, want not ready naming x's manifest", err)
	}
}

// Planted failure: a project's check judges a nested project's export against
// its own release.
func TestCheckProjectLeavesANestedProjectsExportToIt(t *testing.T) {
	t.Parallel()
	const at = "x/docs/rendering-manifest.json"
	export := map[string]string{at: "nope\n"}
	cases := []struct {
		name   string
		pin    string
		folder string
		want   int
	}{
		{"an export below a nested project is left to it", nestedPin, "", 0},
		{"an export below a folder with no pin is judged", "", "", 1},
		{"an export below a folder whose pin is no pin is judged", "nope\n", "", 1},
		{"a nested project's own check judges its export", nestedPin, "x", 1},
	}
	for _, c := range cases {
		files := maps.Clone(export)
		if c.pin != "" {
			files["x/.gragas/pin.json"] = c.pin
		}
		w, l := nestedProject(t, "format: 1\nparts: [go]\n", files)
		if c.folder != "" {
			l.Folder, l.PinPath = c.folder, c.folder+"/.gragas/pin.json"
		}
		got, err := checkIn(t, w, l, packages())
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if f := ofKind(got, model.GateRenderingEdited); len(f) != c.want {
			t.Errorf("%s: findings = %+v, want %d", c.name, f, c.want)
		}
	}
}
