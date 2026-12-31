package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitKeepsTheCommitItsLockHolds: over a lock that holds the release at a
// commit, and a tag that names another commit with the same tree, init leaves
// the lock's commit and warns with both, in a run that moves the parts and in
// one with nothing to write, and again the next time. A lock that names no
// commit takes the tag's when it is made again.
// Risk: the one trace of a moved tag goes from the lock, and nobody was told.
func TestInitKeepsTheCommitItsLockHolds(t *testing.T) {
	t.Parallel()
	one, two := strings.Repeat("b", 40), strings.Repeat("c", 40)
	for name, c := range map[string]struct {
		held, tag string
		moves     bool
		want      string // the commit the lock names afterwards
	}{
		"the parts move, the tag moved":       {held: one, tag: two, moves: true, want: one},
		"the parts move, the tag stays":       {held: one, tag: one, moves: true, want: one},
		"the parts move, the lock has none":   {tag: two, moves: true, want: two},
		"nothing to write, the tag moved":     {held: one, tag: two, want: one},
		"nothing to write, and the tag stays": {held: one, tag: one, want: one},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, f := placingWorld(t, placingRelease(t))
			root := w.Seed("proj", map[string]string{})
			hosted(w, root)
			f.Parts = []string{"base"}
			tagAt := func(commit string) {
				w.SeedTag(bookFrom, "v0.9.0", commit, porttest.TagMessage("fixture-parent", "0.9.0", f.ContentHash))
			}
			lockNow := func() model.LockRecord {
				t.Helper()
				data, _ := w.File(root, ".gragas/lock.json")
				lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(data))
				if err != nil {
					t.Fatal(err)
				}
				return lock
			}
			tagAt(one)
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			if c.held == "" {
				data, _ := w.File(root, ".gragas/lock.json")
				if err := w.Ports().Writer.Replace(root, ".gragas/lock.json", []byte(lockWith(t, data, func(l *model.LockRecord) { l.Head().Commit = "" }))); err != nil {
					t.Fatal(err)
				}
			}
			tagAt(c.tag)
			if c.moves {
				f.Parts, f.Moves = []string{"base", "std"}, true
			}
			moved := c.held != "" && c.held != c.tag
			for _, run := range []string{"first", "next"} {
				out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
				if !ok && !out.Nothing {
					t.Fatalf("the %s run has no plan: %+v, %v", run, out.Refusal, out.Cause)
				}
				warns := slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
					return s.Title == "warning" && strings.Contains(strings.Join(s.Lines, "\n"), "the lock holds it at "+c.held+" and it names "+c.tag+" now")
				})
				if warns != moved {
					t.Errorf("the %s run warns of a moved tag: %t, want %t, in %+v", run, warns, moved, out.Plan.Sections)
				}
				if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
					t.Fatalf("the %s run ends %s: %+v, %v", run, done.Word, done.Refusal, done.Cause)
				}
				if got := lockNow().First().Commit; got != c.want {
					t.Errorf("after the %s run the lock names %q, want %q", run, got, c.want)
				}
			}
		})
	}
}
