package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// noBlob is a History that cannot read one path at the merge base.
type noBlob struct {
	port.History
	path string
}

func (h noBlob) Blob(ctx context.Context, root model.Root, rev, p string) ([]byte, error) {
	if p == h.path {
		return nil, errors.New("the object is missing")
	}
	return h.History.Blob(ctx, root, rev, p)
}

// noOpen is a tree that cannot open one path.
type noOpen struct {
	fstest.MapFS
	path string
}

func (f noOpen) Open(name string) (fs.File, error) {
	if name == f.path {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return f.MapFS.Open(name)
}

// pairAudit is a repository of the files base at the merge base and work in
// the work tree, every work path tracked.
func pairAudit(t *testing.T, base, work map[string]string) coreapi.RepoAudit {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("repo", work)
	w.SeedRepo(root, porttest.Repo{Index: work,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	src := fstest.MapFS{}
	for p, text := range work {
		src[p] = &fstest.MapFile{Data: []byte(text)}
	}
	return coreapi.RepoAudit{History: w.Ports().History, FileNames: w.Ports().FileNames, Root: root, Rules: rules(), Counting: linterCounting(), Src: src}
}

// TestAFileThatCannotBeReadIsLeftOutOfTheCountOnBothSides: a file past the
// read cap or one that cannot be read, at the merge base or in the work tree,
// is named as not counted, its lines stand on neither side, and every other
// file is still counted. Planted failures: a base file past the cap stops
// every count; a work file past the cap leaves its base lines in the total,
// so a new directive elsewhere is hidden.
func TestAFileThatCannotBeReadIsLeftOutOfTheCountOnBothSides(t *testing.T) {
	t.Parallel()
	past := directive + "// " + strings.Repeat("a", 8<<20) + "\n"
	for _, tc := range []struct {
		name, base, work, why string
		change                func(*coreapi.RepoAudit)
	}{
		{"past the cap at the base", past, directive, "a.go is larger than 8 MiB at the merge base and was not counted", nil},
		{"past the cap in the work tree", directive, past, "a.go is larger than 8 MiB and was not counted", nil},
		{"unreadable at the base", keptLength, directive, "a.go could not be read at the merge base and was not counted", func(a *coreapi.RepoAudit) {
			a.History = noBlob{a.History, "a.go"}
		}},
		{"unreadable in the work tree", directive, directive, "a.go could not be read and was not counted", func(a *coreapi.RepoAudit) {
			a.Src = noOpen{a.Src.(fstest.MapFS), "a.go"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := pairAudit(t, map[string]string{"a.go": tc.base, "b.go": keptLength}, map[string]string{"a.go": tc.work, "b.go": directive})
			if tc.change != nil {
				tc.change(&a)
			}
			r := coreapi.CheckRepo(context.Background(), a)
			var got []string
			for _, f := range r.Findings {
				if f.Key == audit.KeyDirective {
					got = append(got, f.File)
				}
			}
			if len(got) != 1 || got[0] != "b.go" {
				t.Errorf("directive findings in %v, want b.go alone; rows %v", got, r.NotChecked)
			}
			named := false
			for _, n := range r.NotChecked {
				named = named || strings.Contains(n.Why, tc.why)
			}
			if !named {
				t.Errorf("no row says %q; rows %v", tc.why, r.NotChecked)
			}
		})
	}
}

// TestADirectiveMovedOutOfADeletedFileIsNotNew: a file gone from the work
// tree is deleted, not unreadable, so its base lines still stand. Planted
// failure: every unread path left out of the base.
func TestADirectiveMovedOutOfADeletedFileIsNotNew(t *testing.T) {
	t.Parallel()
	a := pairAudit(t, map[string]string{"a.go": directive, "b.go": keptLength}, map[string]string{"a.go": directive, "b.go": directive})
	delete(a.Src.(fstest.MapFS), "a.go")
	if got := directives(a); len(got) != 0 {
		t.Errorf("findings %v, want none: the line moved", got)
	}
}
