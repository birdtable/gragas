package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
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

// TestACountedFileThatCannotBeCounted: one that differs from the merge base and
// cannot be counted on a side, or is new and cannot be read, ends the run not
// ready and is named; one that is as at the merge base, or was deleted, is a
// part row, as is one past the cap at the merge base alone that now holds no
// counted line, which the change that shrinks it must be able to land. Every other file is counted all the same. Planted failures: a part
// row for a changed file, which ends the run done with a new directive in it;
// a run that stops at the first such file.
func TestACountedFileThatCannotBeCounted(t *testing.T) {
	t.Parallel()
	past := directive + "// " + strings.Repeat("a", 8<<20) + "\n"
	pastBlob := directive + "// " + strings.Repeat("a", 5<<20) + "\n"
	unopened := func(a *coreapi.RepoAudit) { a.Src = noOpen{a.Src.(fstest.MapFS), "a.go"} }
	noBase := func(a *coreapi.RepoAudit) { a.History = noBlob{a.History, "a.go"} }
	for _, tc := range []struct {
		name, base, work, why string
		cause                 model.GateCause // "" where the run ends done
		change                func(*coreapi.RepoAudit)
	}{
		{"changed and past the cap", keptLength, past, "a.go is larger than 8 MiB and was not counted", model.CauseFile, nil},
		{"new and past the cap", "", past, "a.go is larger than 8 MiB and was not counted", model.CauseFile, nil},
		{"unchanged and past the cap", past, past, "a.go is larger than 8 MiB and was not counted", "", nil},
		{"changed and unreadable", keptLength, directive, "a.go could not be read and was not counted", model.CauseFile, unopened},
		{"new and unreadable", "", directive, "a.go could not be read and was not counted", model.CauseFile, unopened},
		{"unchanged and unreadable", directive, directive, "a.go could not be read and was not counted", "", unopened},
		{"changed, past the cap at the base", past, directive, "a.go is too large to be read at the merge base and was not counted", model.CauseBaseCopy, nil},
		{"shrunk to no counted line, past the cap at the base", past, "package a\n", "a.go is too large to be read at the merge base and was not counted", "", nil},
		{"deleted, past the cap at the base", past, "", "a.go is too large to be read at the merge base and was not counted", "", nil},
		{"changed, past one read of git at the base", pastBlob, directive, "a.go is too large to be read at the merge base and was not counted", model.CauseBaseCopy, nil},
		{"deleted, past one read of git at the base", pastBlob, "", "a.go is too large to be read at the merge base and was not counted", "", nil},
		{"changed, unreadable at the base", keptLength, directive, "a.go could not be read at the merge base and was not counted", model.CauseHistory, noBase},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			base, work := map[string]string{"b.go": keptLength}, map[string]string{"b.go": directive}
			if tc.base != "" {
				base["a.go"] = tc.base
			}
			if tc.work != "" {
				work["a.go"] = tc.work
			}
			a := pairAudit(t, base, work)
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
			if !slices.Equal(got, []string{"b.go"}) {
				t.Errorf("directive findings in %v, want b.go alone; rows %v", got, r.NotChecked)
			}
			if !slices.ContainsFunc(r.NotChecked, func(n coreapi.ConfigNotChecked) bool { return strings.Contains(n.Why, tc.why) }) {
				t.Errorf("no row says %q; rows %v", tc.why, r.NotChecked)
			}
			check := model.ProjectCheck{NotChecked: r.Unjudged}
			var causes []model.GateCause
			for _, n := range check.Unjudged() {
				causes = append(causes, n.Cause)
			}
			word, want := model.Done, []model.GateCause(nil)
			if tc.cause != "" {
				word, want = model.NotReady, []model.GateCause{tc.cause}
			}
			if check.Word() != word || !slices.Equal(causes, want) {
				t.Errorf("the run ends %v for %v, want %v for %v", check.Word(), causes, word, want)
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

// TestAShrunkFileWithOnlyAnUnboundCountIsAPartRow: a file past the cap at the
// merge base alone ends the run not ready only for a counted line that a rule
// binds. Planted failure: any counted line holds the run.
func TestAShrunkFileWithOnlyAnUnboundCountIsAPartRow(t *testing.T) {
	t.Parallel()
	skip := "package p\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { t.Skip() }\n"
	past := skip + "// " + strings.Repeat("a", 8<<20) + "\n"
	for bound, cause := range map[bool]model.GateCause{true: model.CauseBaseCopy, false: ""} {
		a := pairAudit(t, map[string]string{"a_test.go": past}, map[string]string{"a_test.go": skip})
		if !bound {
			delete(a.Rules, audit.KeyDebt)
		}
		var got model.GateCause
		for _, n := range (model.ProjectCheck{NotChecked: coreapi.CheckRepo(context.Background(), a).Unjudged}).Unjudged() {
			got = n.Cause
		}
		if got != cause {
			t.Errorf("debt bound %v: the run ends for %q, want %q", bound, got, cause)
		}
	}
}
