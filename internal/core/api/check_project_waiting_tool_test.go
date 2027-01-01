package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProjectThatNamesThePlaceIsBuiltTheFileItsReleaseShipsNone: every binding
// of the tool waits for a place, so the release ships no file for it; a project
// that names the place is held to the file its plugin builds, and one that
// names none has no file of the tool.
//
// Risk: the release has no file to place, and no project can use the tool.
func TestAProjectThatNamesThePlaceIsBuiltTheFileItsReleaseShipsNone(t *testing.T) {
	t.Parallel()
	const built = "deny ui/**\n"
	const named = `"places":{"views":["ui/**"]},`
	one := oneStandinRule(t)
	waits := func(book string) string {
		const was = `"key": "a", "target": "source", "severity": "error",`
		return strings.Replace(one(book), was, was+` "options": {"deny": [null]}, "fills": {"/deny/0": "views"},`, 1)
	}
	installs := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
			read, ok := bookIn(data)
			read.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
			return read, ok
		})
		p := reads(w, root)
		p.Facts.Build.Inputs = nil
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
		}
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out := plugin.BuildResponse{Files: []plugin.BuiltFile{}}
			if len(in.Packages) > 0 && len(in.Packages[0].Entries) > 0 {
				out.Files = append(out.Files, plugin.BuiltFile{Path: "standin.conf", Role: plugin.RoleBuilt, Text: built})
			}
			return out, nil
		}
		return p
	}
	for name, c := range map[string]struct {
		members, have string
		gone, differs bool
		bare          bool
	}{
		"the built file":    {members: named, have: built},
		"another file":      {members: named, have: "deny nothing\n", differs: true},
		"no place is named": {gone: true, bare: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{
				bundle: waits, unshipped: true, members: c.members, have: c.have, held: built, gone: c.gone, bare: c.bare,
				files:    map[string]string{"ui/a.go": "package ui\n"},
				manifest: []string{`"inputs": ["standin.conf"]`, `"inputs": []`},
				install:  runsBy(installs, "standin run"),
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			said := everythingSaid(got)
			if strings.Contains(said, "were not held to release") {
				t.Errorf("check did not hold the placed files: %s", said)
			}
			if c.members == "" && strings.Contains(said, "standin run") {
				t.Errorf("check asks for the run line of a tool with no file: %s", said)
			}
			if c.members == "" && !strings.Contains(said, "no file is placed for standin: ") {
				t.Errorf("check does not say that no file is placed: %s", said)
			}
			if strings.Contains(said, "standin.conf") != c.differs {
				t.Errorf("that the file differs is said: %t, want %t: %s", !c.differs, c.differs, said)
			}
		})
	}
}
