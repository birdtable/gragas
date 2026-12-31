package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// shownWorld is a folder with files and no pin, and the form that follows the
// release of linterPinned for the parts base and ts: its one bound rule is held
// by golangci-lint, of the go part, which a go.mod shows. With two, vale holds
// another, is of the go part too and has no plugin.
func shownWorld(t *testing.T, files map[string]string, two bool) (*porttest.World, model.Root, coreapi.ProjectInit, map[string]string) {
	t.Helper()
	var tag map[string]string
	linterPinned(t, "ts", files, two, releaseShape{tag: &tag})
	w, root, f := projectInitWorldOf(t, tag, "")
	f.ContentHash = w.SeedAnnotatedRelease(bookFrom, "v0.9.0", "fixture-base", tag)
	linterBooks(w, "golangci-lint", ofGo(two)...)
	held := maps.Clone(files)
	held[".git"] = "gitdir: elsewhere\n"
	w.Seed("proj", held)
	w.SeedRepo(root, porttest.Repo{Index: files})
	f.Rulebook, f.Parts = "fixture-base", []string{"base", "ts"}
	f.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	return w, root, f, tag
}

// ofGo are the tools of the go part beside golangci-lint.
func ofGo(two bool) []string {
	if two {
		return []string{"vale"}
	}
	return nil
}

// previewed is the plan of c, which the run must have one of.
func previewed(t *testing.T, c *coreapi.Change) model.Plan {
	t.Helper()
	out, _ := c.Preview(t.Context())
	if len(out.Plan.Sections) == 0 {
		t.Fatalf("the preview ended %q (%v) %+v", out.Word, out.Cause, out.Refusal)
	}
	return out.Plan
}

// shownSaid are the lines of the plan that name a tool of another part than the
// project's, or say why that is not known.
func shownSaid(p model.Plan) []string {
	var out []string
	for _, s := range p.Sections {
		for _, line := range s.Lines {
			if strings.Contains(line, ": seen in ") || strings.Contains(line, ": a config of it") || strings.Contains(line, "whether a unit shows") {
				out = append(out, line)
			}
		}
	}
	return out
}

// countedByCheck are the rows of a check of files, and whether it counts the
// rule of tool among those of other parts, so does not ask for the tool.
func countedByCheck(t *testing.T, files map[string]string, unlisted, two bool, tool string) ([]model.NotChecked, bool) {
	t.Helper()
	w, l, a := linterPinned(t, "ts", files, two)
	linterBooks(w.World, "golangci-lint", ofGo(two)...)
	if unlisted {
		a.OpenHistory = func() (port.History, error) { return nil, errors.New("no history") }
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got.NotChecked, slices.ContainsFunc(got.NotChecked, func(r model.NotChecked) bool { return r.Tool == tool && r.Left != nil && r.Left.OtherParts })
}

// askedByCheck holds what the plan says, said, to check of the same files:
// check asks for each tool where the plan has a line and counts its rule where
// it has none, and a row of check's begins each line that names no config.
// Without the go.mod and the config the lines name, check asks for neither.
func askedByCheck(t *testing.T, files map[string]string, unlisted, two bool, said []string) {
	t.Helper()
	left := maps.Clone(files)
	delete(left, "go.mod")
	delete(left, ".golangci.yml")
	for _, tool := range append([]string{"golangci-lint"}, ofGo(two)...) {
		rows, counted := countedByCheck(t, files, unlisted, two, tool)
		if counted != (len(said) == 0) {
			t.Errorf("check counts the rule of %s: %t, and the plan says %q: %+v", tool, counted, said, rows)
		}
		for _, line := range said {
			if strings.Contains(line, "config") {
				continue
			}
			if !slices.ContainsFunc(rows, func(r model.NotChecked) bool { return r.Msg != "" && strings.HasPrefix(line, r.Msg) }) {
				t.Errorf("no row of check begins %q: %+v", line, rows)
			}
		}
		if rows, counted := countedByCheck(t, left, unlisted, two, tool); !unlisted && !counted {
			t.Errorf("without what the plan names, check still asks for %s: %+v", tool, rows)
		}
	}
}

// TestInitAndUpgradeNameTheToolsCheckAsksForByTheFiles: check asks for a tool
// of a part the pin does not name where the files show that part, or hold the
// tool's config. The plan of init and of upgrade says so, with the tool.
//
// Risk: a project does what init says and is red at its first check. Planted:
// the call taken out of init loses every row of init that says a line, and the
// one out of upgrade those of upgrade.
func TestInitAndUpgradeNameTheToolsCheckAsksForByTheFiles(t *testing.T) {
	t.Parallel()
	const sign = "go: seen in go.mod, and the parts of the project's root don't name it, so its tools are asked for as before (golangci-lint); "
	const config = "golangci-lint: a config of it is there, and the parts of the project's root don't name go, so it is asked for as before; "
	const unlisted = "the project's files could not be listed, so whether a unit shows a part is not known and tools of other parts are asked for as before"
	const both = "go: seen in go.mod, and the parts of the project's root don't name it, so its tools are asked for as before "
	const andConfig = ", or remove the file and the config of golangci-lint if they don't belong there"
	const byTags = "take the part with part:go in --tags"
	const byPin = "take the part with part:go in tags of .gragas/pin.json"
	kept := map[string]string{"a.ts": "x\n", "go.mod": "module x\n", ".golangci.yml": "version: \"2\"\n"}
	unlistedInit := []string{unlisted, config + byTags + ", or remove the config if it doesn't belong there"}
	unlistedUpgrade := []string{unlisted, config + byPin + ", or remove the config if it doesn't belong there"}
	for name, c := range map[string]struct {
		files    map[string]string
		unlisted bool
		two      bool
		// planAlone is set where check of the same files has no row of the line
		planAlone bool
		init      []string
		upgrade   []string
	}{
		"a file of the part": {
			files:   map[string]string{"a.ts": "x\n", "go.mod": "module x\n"},
			init:    []string{sign + byTags + ", or remove the file if it doesn't belong there"},
			upgrade: []string{sign + byPin + ", or remove the file if it doesn't belong there"},
		},
		"a file of the part and a config": {
			files:   map[string]string{"a.ts": "x\n", "go.mod": "module x\n", ".golangci.yml": "version: \"2\"\n"},
			init:    []string{both + "(golangci-lint); " + byTags + andConfig},
			upgrade: []string{both + "(golangci-lint); " + byPin + andConfig},
		},
		"a file of the part, a config and a tool with none": {
			files:   map[string]string{"a.ts": "x\n", "go.mod": "module x\n", ".golangci.yml": "version: \"2\"\n"},
			two:     true,
			init:    []string{both + "(golangci-lint, vale); " + byTags + andConfig},
			upgrade: []string{both + "(golangci-lint, vale); " + byPin + andConfig},
		},
		"nothing of the part": {files: map[string]string{"a.ts": "x\n"}},
		"a config and no file of the part": {
			files:   map[string]string{"a.ts": "x\n", ".golangci.yml": "version: \"2\"\n"},
			init:    []string{config + byTags + ", or remove the config if it doesn't belong there"},
			upgrade: []string{config + byPin + ", or remove the config if it doesn't belong there"},
		},
		"a config of each tool of the part, and files that cannot be listed": {
			files: kept, unlisted: true, planAlone: true, init: unlistedInit, upgrade: unlistedUpgrade,
		},
		"a config, a tool with none, and files that cannot be listed": {
			files: kept, two: true, unlisted: true, init: unlistedInit, upgrade: unlistedUpgrade,
		},
		"the files cannot be listed": {
			files: map[string]string{"a.ts": "x\n"}, unlisted: true,
			init: []string{unlisted}, upgrade: []string{unlisted},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f, tag := shownWorld(t, c.files, c.two)
			listed := f.OpenHistory
			gone := func() (port.History, error) { return nil, errors.New("no history") }
			if c.unlisted {
				f.OpenHistory = gone
			}
			if !c.planAlone {
				askedByCheck(t, c.files, c.unlisted, c.two, c.init)
			}
			if got := shownSaid(previewed(t, newProjectInit(t, w, root, f, true))); !slices.Equal(got, c.init) {
				t.Errorf("init says %q, want %q", got, c.init)
			}

			f.OpenHistory = listed
			if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("outcome = %+v", out)
			}
			w.SeedAnnotatedRelease(bookFrom, "v1.2.0", "fixture-base", tag)
			ask := upProject{}.asked(w)
			ask.OpenHistory = listed
			if c.unlisted {
				ask.OpenHistory = gone
			}
			change, stopped, err := coreapi.Upgrade(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "dry-run"},
				coreapi.UpgradeAsk{Start: string(root), PinFile: pinFile, Project: ask})
			if err != nil || stopped != nil {
				t.Fatalf("Upgrade: %v %+v", err, stopped)
			}
			if got := shownSaid(previewed(t, change)); !slices.Equal(got, c.upgrade) {
				t.Errorf("upgrade says %q, want %q", got, c.upgrade)
			}
		})
	}
}
