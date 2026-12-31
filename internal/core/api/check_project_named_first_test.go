package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oldBase is a history whose merge base of old and HEAD is the commit atRef
// makes. With broken set, no tree of it can be listed.
type oldBase struct {
	port.History
	broken bool
}

func (oldBase) Base(_ context.Context, _ model.Root, ref, _ string) (string, error) {
	if ref != "old" {
		return "", errors.New("no other ref is here")
	}
	return strings.Repeat("a", 40), nil
}

func (h oldBase) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if h.broken {
		return nil, errors.New("a made-up failure")
	}
	return h.History.Files(ctx, root, rev)
}

// TestAPlacedFileWithNothingToNameItYetEndsNothing: in a project with no file
// that could name a placed file, now or at the merge base, the row says which
// must rules are not judged and ends nothing. In a CI's run, with such a file
// there, with one the change took out, and where the merge base can't say it,
// the run is not ready.
//
// Risk: a project is red at its first check; or a change that deletes the file
// which ran the tool turns a run that was not ready into a good one.
// Planted: the row that ends the run in every case; --ci, a file that is there,
// or the merge base not asked; a merge base not read taken for one with no file.
func TestAPlacedFileWithNothingToNameItYetEndsNothing(t *testing.T) {
	t.Parallel()
	none := map[string]string{}
	for name, c := range map[string]struct {
		at     bool
		files  map[string]string
		was    map[string]string // more files at the merge base, nil for no merge base
		links  map[string]string
		broken bool
		ci     bool
		ends   bool
	}{
		"argv, no file":                   {was: none},
		"argv, no file, in CI":            {was: none, ci: true, ends: true},
		"argv, a file that names it not":  {was: none, files: map[string]string{namedTask: "tasks: {}\n"}, ends: true},
		"argv, a file that can't be read": {was: none, files: map[string]string{wiredPreCommit: strings.Repeat("a", 8<<20+1)}, ends: true},
		"argv, a file that is a link":     {was: none, links: map[string]string{namedTask: "a.json"}, ends: true},
		"argv, CI that runs check without --ci": {was: none, files: map[string]string{wiredCI: "jobs:\n  a:\n    steps:\n      - run: gragas check\n"},
			ends: true},
		"argv, a CI file that can't be read":                  {was: none, files: map[string]string{wiredCI: strings.Repeat("a", 8<<20+1)}, ends: true},
		"argv, a CI folder that is a link":                    {was: none, files: map[string]string{"flows/a.txt": "a"}, links: map[string]string{".github/workflows": "flows"}, ends: true},
		"argv, the .github folder a link":                     {was: none, files: map[string]string{"hub/a.txt": "a"}, links: map[string]string{".github": "hub"}, ends: true},
		"argv, a .github at the merge base that is no folder": {was: map[string]string{".github": "hub"}, ends: true},
		"argv, a file at the merge base":                      {was: map[string]string{namedTask: "- " + namedRun + "\n"}, ends: true},
		"argv, a merge base that is not read":                 {was: none, broken: true, ends: true},
		"argv, no merge base":                                 {ends: true},
		"at, no config and no file":                           {at: true, was: none},
		"at, no config and no file, in CI":                    {at: true, was: none, ci: true, ends: true},
		"at, a config that lists it not":                      {at: true, was: none, files: map[string]string{"standin.yml": "ruleDirs: [rules]\n"}, ends: true},
		"at, a file and no config":                            {at: true, was: none, files: map[string]string{namedTask: "tasks: {}\n"}, ends: true},
		"at, a config at the merge base": {at: true, was: map[string]string{"standin.yml": "ruleDirs: [.gragas/presets/standin]\n"},
			ends: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reader := readerOfStandin(t)
			in := placedProject{files: c.files, links: c.links, bundle: boundStandin(t), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
				reader(p, a)
				a.CI = c.ci
				if c.was != nil {
					history := oldBase{History: p.History, broken: c.broken}
					a.BaseRef = "old"
					a.OpenHistory = func() (port.History, error) { return history, nil }
				} else {
					a.OpenHistory = func() (port.History, error) { return basedOn{History: p.History}, nil }
				}
			}}
			if c.at {
				in.manifest = atSetting()
			}
			if c.was != nil {
				in.atRef = func(files map[string]string) {
					delete(files, ".git") // no tree of git holds one
					for at := range c.files {
						delete(files, at)
					}
					maps.Copy(files, c.was)
				}
			}
			got, _, err := in.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var rows []model.NotChecked
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, placedAt) && strings.Contains(n.Msg, "; not judged: go.errors.9") {
					rows = append(rows, n)
				}
			}
			if len(rows) != 1 || !slices.Contains(got.Unread, "go.errors.9") {
				t.Fatalf("check says %+v, unread %v, want one row and its must rule not judged", got.NotChecked, got.Unread)
			}
			if !c.ends && !strings.Contains(rows[0].Msg, "; add to ") || got.NotJudged() == 0 {
				t.Errorf("the row gives no line to add, or the closing line counts %d not judged:\n%s", got.NotJudged(), rows[0].Msg)
			}
			if ends := len((model.ProjectCheck{NotChecked: rows}).Unjudged()) > 0; ends != c.ends {
				t.Errorf("the row ends the run: %t, want %t:\n%s", ends, c.ends, rows[0].Msg)
			}
		})
	}
}
