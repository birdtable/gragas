package coreapi_test

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAChangeThatRemovesAPathKeepsTheSkipAtIt: the skip that excuses a removal
// is no finding in the change that removes its path, and is one after it. With
// no merge base the project's files alone decide.
// Planted failure: the path is looked for in the project's files alone.
func TestAChangeThatRemovesAPathKeepsTheSkipAtIt(t *testing.T) {
	t.Parallel()
	const gone = ".gragas/checks.json"
	for name, c := range map[string]struct {
		base, ref string
		found     bool
	}{
		"the change that removes it": {gone, "origin/main", false},
		"one change later":           {"", "origin/main", true},
		"no merge base":              {gone, "", true},
	} {
		for _, folder := range []string{"", "svc"} {
			t.Run(name+" in "+cmp.Or(folder, "the root"), func(t *testing.T) {
				t.Parallel()
				work := map[string]string{path.Join(folder, "Taskfile.yml"): taskfileWith}
				base := maps.Clone(work)
				if c.base != "" {
					base[path.Join(folder, c.base)] = "{}\n"
				}
				w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), work, "go")
				w.SeedRepo(l.Root, porttest.Repo{Index: work,
					Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
					Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
				l.Folder = folder
				l.Pin.Skips = []model.Skip{skipAt("go.errors.1", gone, "2027-01-01")}
				a := asked()
				a.BaseRef = c.ref
				a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
				got, err := checkIn(t, w, l, a)
				if err != nil {
					t.Fatal(err)
				}
				found := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
					return f.Kind == model.GateOrphanedWaiver && f.Entity == "skip of go.errors.1"
				})
				if found != c.found {
					t.Errorf("found: %v, want %v: %+v", found, c.found, got.Findings)
				}
			})
		}
	}
}

// errUnlisted is the failure of a history that cannot list a commit.
var errUnlisted = errors.New("the tree cannot be read\x1b[2J")

// unlisting fails to list the merge base, and lists every other revision.
type unlisting struct{ port.History }

func (u unlisting) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if rev == "c0" {
		return nil, errUnlisted
	}
	return u.History.Files(ctx, root, rev)
}

// TestAMergeBaseThatCannotBeListedJudgesNoMissingPath: a path that is missing
// is then neither a finding nor passed in silence, and with none missing the
// merge base is not listed.
// Planted failure: a history that fails is read as one that held nothing.
func TestAMergeBaseThatCannotBeListedJudgesNoMissingPath(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in   string
		rows int
	}{"a missing path": {"gone", 1}, "no missing path": {"Taskfile.yml", 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			work := map[string]string{"Taskfile.yml": taskfileWith}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), work, "go")
			w.SeedRepo(l.Root, porttest.Repo{Index: work,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: work}}})
			l.Pin.Skips = []model.Skip{skipAt("go.errors.1", c.in, "2027-01-01"), skipAt("go.errors.1", c.in, "2027-02-01")}
			a := asked()
			a.BaseRef = "origin/main"
			a.OpenHistory = func() (port.History, error) { return unlisting{w.Ports().History}, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if f := ofKind(got, model.GateOrphanedWaiver); len(f) != 0 {
				t.Errorf("findings %+v, want none", f)
			}
			rows := 0
			for _, r := range got.NotChecked {
				if strings.HasPrefix(r.Msg, "whether a path of a skip is in the project was not checked") {
					if strings.ContainsRune(r.Msg, '\x1b') {
						t.Errorf("the history's words are not escaped: %q", r.Msg)
					}
					rows++
				}
			}
			if rows != c.rows {
				t.Errorf("%d rows, want %d: %+v", rows, c.rows, got.NotChecked)
			}
		})
	}
}
