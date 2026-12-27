package coreapi_test

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// What the holds file says of own lines and suppressions: a number only where
// everything it counts was looked at, and null where it was not.

const holdsAt = ".gragas/holds.json"

// keptRecord keeps the bytes a run writes to the holds file.
type keptRecord struct {
	port.Writer
	file *string
}

func (k keptRecord) Replace(root model.Root, path string, data []byte) error {
	if strings.HasSuffix(path, "holds.json") {
		*k.file = string(data)
	}
	return k.Writer.Replace(root, path, data)
}

// counted runs the check of c and returns what it got and the holds file it
// wrote.
func counted(t *testing.T, c placedProject) (model.ProjectCheck, string) {
	t.Helper()
	var file string
	wrap := c.wrap
	c.wrap = func(p *port.Ports, a *coreapi.ProjectAsk) {
		if wrap != nil {
			wrap(p, a)
		}
		a.Files.Holds = holdsAt
		p.Writer = keptRecord{p.Writer, &file}
	}
	got, _, err := c.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if file == "" {
		t.Fatalf("no holds file was written: %+v", got.NotChecked)
	}
	return got, file
}

// wantSaid fails unless the file holds each of want.
func wantSaid(t *testing.T, file string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(file, w) {
			t.Errorf("the holds file does not say %s:\n%s", w, file)
		}
	}
}

// wantCount fails unless the file says field as want does, or, where want is
// "", says it null: it was not counted.
func wantCount(t *testing.T, file, field, want string) {
	t.Helper()
	if want == "" {
		want = `"` + field + `": null`
	}
	wantSaid(t, file, want)
}

// Planted failure: a number for own lines that no plugin looked at, or a null
// where every one was looked at.
func TestTheHoldsFileCountsOwnLinesOnlyWhereTheyWereLookedAt(t *testing.T) {
	t.Parallel()
	fails := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{}, errors.New("the module trapped")
		}
		return p
	}
	unread := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{Unread: []plugin.Unread{{File: ownAt, Why: "no such form"}}}, nil
		}
		return p
	}
	for name, c := range map[string]struct {
		in   placedProject
		want string
	}{
		"counted, none found":      {placedProject{}, `"own_unexplained": 0`},
		"added, covered, stricter": {placedProject{own: "d on\na on\nb on {\"max\":2}\n"}, `"own_unexplained": 1`},
		"the compare fails":        {placedProject{own: "d on\n", install: fails}, ""},
		"a file not read":          {placedProject{own: "d on\n", install: unread}, ""},
		"ended before compare":     {placedProject{own: "d on\n", install: func(*porttest.World, model.Root) *porttest.StandinPlugin { return nil }}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, file := counted(t, c.in)
			wantCount(t, file, "own_unexplained", c.want)
		})
	}
}

// Planted failure: a project's config that no rule of the tool reads is counted
// from and is not of the record, so the number stays after it changes.
func TestAConfigComparedIsOneTheRecordIsMadeOver(t *testing.T) {
	t.Parallel()
	_, file := counted(t, placedProject{own: "d on\n"})
	wantSaid(t, file, `"`+ownAt+`"`)
}

// Planted failure: a count of suppressions of nothing said as null, or a count
// taken without a merge base or with a file unread said as a number.
func TestTheHoldsFileCountsSuppressionsOnlyWhereEveryFileWasRead(t *testing.T) {
	t.Parallel()
	const comment = "var A = 1 //nolint\n"
	for name, c := range map[string]struct {
		source string
		base   string
		lost   bool
		want   string
	}{
		"none":            {"package a\n", "c0", false, `"suppressed": []`},
		"one":             {"package a\n" + comment, "c0", false, `"suppressed": [`},
		"no merge base":   {"package a\n" + comment, "", false, ""},
		"a file not read": {"package a\n" + comment, "c0", true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.go": c.source}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")), files, "go")
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: c.base, {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{"a.go": "package a\n"}}}})
			a := asked()
			a.BaseRef = "origin/main"
			a.Files.Holds = holdsAt
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			p := w.Ports()
			if c.lost {
				p.Tree = lostFile{p.Tree, "a.go"}
			}
			if _, err := coreapi.CheckProjectLoaded(t.Context(), p, l, a); err != nil {
				t.Fatal(err)
			}
			b, err := w.Ports().Tree.Read(l.Root, holdsAt)
			if err != nil {
				t.Fatal(err)
			}
			wantCount(t, string(b), "suppressed", c.want)
			if c.want == `"suppressed": [` && strings.Contains(string(b), `"suppressed": []`) {
				t.Errorf("counted none:\n%s", b)
			}
		})
	}
}

// lostFile is a tree whose folders fail to open one file.
type lostFile struct {
	port.Tree
	name string
}

func (l lostFile) FS(root model.Root) (fs.FS, error) {
	got, err := l.Tree.FS(root)
	if err != nil {
		return nil, fmt.Errorf("fs: %w", err)
	}
	return lostFS{got, l.name}, nil
}

type lostFS struct {
	fs.FS
	name string
}

func (l lostFS) Open(name string) (fs.File, error) {
	if name == l.name {
		return nil, fs.ErrPermission
	}
	f, err := l.FS.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}
	return f, nil
}

// TestARowAboutAPlaceLeavesTheOwnLinesCounted: a row about a place leaves the
// count a number where every tool was compared.
//
// Risk: the holds file says null of lines that were looked at.
func TestARowAboutAPlaceLeavesTheOwnLinesCounted(t *testing.T) {
	t.Parallel()
	got := checkedWithPlace(t, "")
	if got.Holds == nil || got.Holds.OwnUnexplained == nil {
		t.Errorf("the record is %+v; want the own lines counted\n%s", got.Holds, placeRows(got))
	}
}

// TestAToolHeldBackByThePlacesLeavesTheOwnLinesUncounted: a tool the refused
// places hold back was not looked at.
//
// Risk: its lines are counted as none.
func TestAToolHeldBackByThePlacesLeavesTheOwnLinesUncounted(t *testing.T) {
	t.Parallel()
	fills := func(book string) string {
		const rule = `"statement": "Name the operation that failed in the message.",`
		return strings.Replace(strings.Replace(book, rule, rule+`
          "bindings": [{"tool": "standin", "target": "source", "key": "deny", "value": true, "severity": "error",
            "rung": 1, "run_point": "commit", "options": {"deny": [null]}, "fills": {"/deny/0": "views"}}],`, 1),
			`"rules": [`, `"vocabulary": {"places": [{"id": "views", "shape": "paths", "line": "where the views lie", "example": "[\"a/**\"]"}]},
          "rules": [`, 1)
	}
	got, _, err := placedProject{own: "d on\n", bundle: fills, members: `"places":{"nowhere":["a/**"]},`}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if got.OwnCounted || !strings.Contains(placeRows(got), "the files placed for standin were not held") {
		t.Errorf("counted %v; want the tool held back and uncounted\n%s", got.OwnCounted, placeRows(got))
	}
}
