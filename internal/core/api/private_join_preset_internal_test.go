package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// Planted failure: a join takes a private rulebook's preset where a public one
// ships {} at the same path, and the file is placed, or handed to a build, as
// it is.
func TestAJoinPlacesNoPrivatePresetAtAPublicPath(t *testing.T) {
	t.Parallel()
	const at, preset = "plugins/standin/1.0.0/", "presets/standin/standin.conf"
	mod := "\x00asm\x01\x00\x00\x00"
	placed := `{"contract": 4, "needs": [], "kind": "tool", "name": "standin", "version": "1.0.0", "tool": "standin", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], ` +
		`"delivery": "place", "extends": false, "place": ["standin.conf"], "setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, ` +
		`"programs": [{"id": "standin", "path": "bin/standin", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
	built := strings.Replace(placed, `"provides": ["entries"]`, `"provides": ["entries", "build"], "build": {"names": ["standin.conf"], "inputs": ["standin.conf"], "mark": false, "own": "project.json"}`, 1)
	rules := []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{{Tool: "standin", Severity: model.SeverityError}}}}
	for how, manifest := range map[string]string{"a placed file": placed, "a build's input": built} {
		for name, c := range map[string]struct {
			open   string
			marked bool
			kept   bool
		}{
			"{} in the public one": {open: "{}\n", kept: true},
			"the same bytes":       {open: "MARKERWORD\n"},
			"a marked project":     {open: "{}\n", marked: true},
		} {
			w := porttest.NewWorld(t)
			release1 := func(root, text string, marked, private bool) pinnedRelease {
				files := map[string]string{at + "plugin.json": manifest, at + "plugin.wasm": mod, preset: text}
				got := release.Fetched{Root: w.Seed(root, files)}
				for path, data := range files {
					got.List.Files = append(got.List.Files, release.Entry{Path: path, Digest: digest.Hex([]byte(data))})
				}
				return pinnedRelease{held: got, pin: pinned{marked: marked}, whole: model.Whole(model.Book{Identity: model.RulebookIdentity{Private: private}, Rules: rules})}
			}
			closed := release1("/releases/closed", "MARKERWORD\n", c.marked, true)
			open := release1("/releases/open", c.open, false, false)
			for _, entries := range [][]pinnedRelease{{closed, open}, {open, closed}} {
				// the join took the private one's file, as a {} gives way to it
				from := pinnedRelease{held: closed.held, pin: closed.pin, whole: model.Whole(model.Book{Rules: rules}), entries: entries}
				out, err := placesOf(w.Ports().Tree, from, nil, placedProject{})
				if err != nil {
					t.Fatal(err)
				}
				uncut, err := uncutRules(w.Ports().Tree, from, from.whole.Unshown())
				if err != nil {
					t.Fatal(err)
				}
				written := len(out.files) > 0 || slices.Contains(out.builds, "standin")
				if written == c.kept || (len(uncut) == 1) != c.kept {
					t.Errorf("%s, %s: placed %v, built %v, unchecked %v; want kept back %t", how, name, out.files, out.builds, uncut, c.kept)
				}
			}
		}
	}
}
