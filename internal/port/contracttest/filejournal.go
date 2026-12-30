package contracttest

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FileJournalSetup is the FileJournal under test, two empty roots it writes
// in, both opened, and the Tree that reads them and the Writer that changes a
// file of them from outside a run.
type FileJournalSetup struct {
	J           port.FileJournal
	T           port.Tree
	W           port.Writer
	Root, Other model.Root
}

// FileJournalMaker makes the setup for one subtest.
type FileJournalMaker func(t *testing.T) FileJournalSetup

// FileJournal runs the FileJournal suite against the port build answers.
func FileJournal(t *testing.T, build FileJournalMaker) {
	t.Helper()
	fileJournalDone(t, build)
	fileJournalEnds(t, build)
	fileJournalLive(t, build)
	fileJournalLeftOpen(t, build)
	fileJournalRefusals(t, build)
}

// outside writes content to p of root past any run.
func (s FileJournalSetup) outside(t *testing.T, root model.Root, p, content string) {
	t.Helper()
	if err := s.W.Replace(root, p, []byte(content)); err != nil {
		t.Fatalf("Writer.Replace(%s) = %v", p, err)
	}
}

// holds fails the test unless the file p of Root is content, or is not there
// when there is false.
func (s FileJournalSetup) holds(t *testing.T, p, content string, there bool) {
	t.Helper()
	got, err := s.T.Read(s.Root, p)
	switch {
	case !there && !errors.Is(err, fs.ErrNotExist):
		t.Errorf("Read(%s) = %q, %v; want no file", p, got, err)
	case there && (err != nil || string(got) != content):
		t.Errorf("Read(%s) = %q, %v; want %q", p, got, err, content)
	}
}

func (s FileJournalSetup) begin(t *testing.T, root model.Root, run string, extra []byte) port.FileChange {
	t.Helper()
	c, err := s.J.Begin(root, run, extra)
	if err != nil {
		t.Fatalf("Begin(%s) = %v", run, err)
	}
	return c
}

func (s FileJournalSetup) runs(t *testing.T) []model.FileRun {
	t.Helper()
	runs, err := s.J.Runs(s.Root)
	if err != nil {
		t.Fatalf("Runs = %v", err)
	}
	return runs
}

// ids is each run's name and outcome, in the order answered.
func ids(runs []model.FileRun) []string {
	var out []string
	for _, r := range runs {
		out = append(out, r.ID+":"+r.Outcome)
	}
	return out
}

// did fails the test when an operation of a run failed.
func did(t *testing.T, errs ...error) {
	t.Helper()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("operation %d = %v", i+1, err)
		}
	}
}

// threeWrites seeds Root with two files, begins run and replaces one, makes
// one in a folder that is not there by an append, and removes the other.
func (s FileJournalSetup) threeWrites(t *testing.T, run string, extra []byte) port.FileChange {
	t.Helper()
	s.outside(t, s.Root, "a.txt", "old a")
	s.outside(t, s.Root, "b.txt", "old b")
	c := s.begin(t, s.Root, run, extra)
	did(t,
		c.Replace("a.txt", []byte("new a"), digest.Hex([]byte("old a"))),
		c.Append("sub/log.txt", []byte("one\n")),
		c.Append("sub/log.txt", []byte("two\n")),
		c.Remove("b.txt"),
	)
	return c
}

func fileJournalDone(t *testing.T, build FileJournalMaker) {
	t.Helper()
	t.Run("a run done keeps what it wrote and says what it kept", func(t *testing.T) {
		s := build(t)
		if got := s.runs(t); len(got) != 0 {
			t.Fatalf("Runs of a root with no journal = %v, want none", ids(got))
		}
		did(t, s.threeWrites(t, "first", []byte(`{ "command": "x" }`)).Done())
		s.holds(t, "a.txt", "new a", true)
		s.holds(t, "sub/log.txt", "one\ntwo\n", true)
		s.holds(t, "b.txt", "", false)
		runs := s.runs(t)
		if !slices.Equal(ids(runs), []string{"first:" + model.RunDone}) {
			t.Fatalf("Runs = %v, want the one done", ids(runs))
		}
		r := runs[0]
		if r.Began <= 0 || string(r.Extra) != `{"command":"x"}` {
			t.Errorf("run began %d with extra %s, want an instant and the extra compacted", r.Began, r.Extra)
		}
		sum := func(s string) string { return digest.Hex([]byte(s)) }
		want := []model.FileKept{
			{Path: "a.txt", Existed: true, Before: sum("old a"), After: sum("new a")},
			{Path: "sub/log.txt", After: sum("one\ntwo\n")},
			{Path: "b.txt", Existed: true, Before: sum("old b")},
		}
		got := slices.Clone(r.Kept)
		for i := range got {
			if !filepath.IsAbs(got[i].At) {
				t.Errorf("%s is kept at %q, want an absolute path", got[i].Path, got[i].At)
			}
			got[i].At = ""
		}
		if !slices.Equal(got, want) {
			t.Errorf("Kept = %+v, want %+v", got, want)
		}
	})
}

func fileJournalEnds(t *testing.T, build FileJournalMaker) {
	t.Helper()
	t.Run("a run rolled back gives every file its old bytes", func(t *testing.T) {
		s := build(t)
		did(t, s.threeWrites(t, "first", nil).RollBack())
		s.holds(t, "a.txt", "old a", true)
		s.holds(t, "b.txt", "old b", true)
		s.holds(t, "sub/log.txt", "", false)
		runs := s.runs(t)
		if !slices.Equal(ids(runs), []string{"first:" + model.RunRolledBack}) || runs[0].Extra != nil {
			t.Errorf("Runs = %v, want the one rolled back with no extra", ids(runs))
		}
	})
	t.Run("an ended change refuses everything", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		did(t, c.Done())
		for name, err := range map[string]error{
			"Replace": c.Replace("a.txt", nil, ""), "Append": c.Append("a.txt", nil), "Remove": c.Remove("a.txt"),
			"Done": c.Done(), "RollBack": c.RollBack(),
		} {
			if err == nil {
				t.Errorf("%s on an ended change = nil, want it refused", name)
			}
		}
		s.holds(t, "a.txt", "", false)
	})
	t.Run("runs are answered from the newest and an ended one is forgotten", func(t *testing.T) {
		s := build(t)
		did(t, s.begin(t, s.Root, "first", nil).Done())
		did(t, s.begin(t, s.Root, "second", nil).Done())
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"second:done", "first:done"}) {
			t.Fatalf("Runs = %v, want the newest first", got)
		}
		did(t, s.J.Forget(s.Root, "first"))
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"second:done"}) {
			t.Errorf("Runs after Forget = %v", got)
		}
		if err := s.J.Forget(s.Root, "first"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Forget of a run not held = %v, want fs.ErrNotExist", err)
		}
	})
	t.Run("a forget of no run is no error and forgets none", func(t *testing.T) {
		s := build(t)
		did(t, s.J.Forget(s.Root, ""))
		if got := ids(s.runs(t)); len(got) != 0 {
			t.Errorf("Runs after a Forget of no run = %v, want none", got)
		}
		did(t, s.begin(t, s.Root, "first", nil).Done())
		did(t, s.J.Forget(s.Root, ""))
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"first:done"}) {
			t.Errorf("Runs after a Forget of no run = %v, want the one there was", got)
		}
	})
}

func fileJournalLive(t *testing.T, build FileJournalMaker) {
	t.Helper()
	t.Run("a live change holds its root and no other", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		if _, err := s.J.Begin(s.Root, "second", nil); !errors.Is(err, port.ErrHeld) {
			t.Errorf("Begin over a live change = %v, want ErrHeld", err)
		}
		if err := s.J.Recover(s.Root); !errors.Is(err, port.ErrHeld) {
			t.Errorf("Recover over a live change = %v, want ErrHeld", err)
		}
		if err := s.J.Forget(s.Root, "first"); !errors.Is(err, port.ErrHeld) {
			t.Errorf("Forget over a live change = %v, want ErrHeld", err)
		}
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"first:"}) {
			t.Errorf("Runs = %v, want the open one", got)
		}
		did(t, s.begin(t, s.Other, "first", nil).Done(), c.Done())
	})
}

func fileJournalLeftOpen(t *testing.T, build FileJournalMaker) {
	t.Helper()
	t.Run("a file changed from outside leaves the run open until it is as the run left it", func(t *testing.T) {
		s := build(t)
		c := s.threeWrites(t, "first", nil)
		s.outside(t, s.Root, "a.txt", "another hand")
		if err := c.RollBack(); !errors.Is(err, port.ErrFileChanged) {
			t.Fatalf("RollBack over a changed file = %v, want ErrFileChanged", err)
		}
		if _, err := s.J.Begin(s.Root, "second", nil); !errors.Is(err, port.ErrRunOpen) {
			t.Errorf("Begin over an open run = %v, want ErrRunOpen", err)
		}
		if err := s.J.Forget(s.Root, "first"); !errors.Is(err, port.ErrRunOpen) {
			t.Errorf("Forget of an open run = %v, want ErrRunOpen", err)
		}
		if err := s.J.Recover(s.Root); !errors.Is(err, port.ErrFileChanged) {
			t.Errorf("Recover over a changed file = %v, want ErrFileChanged", err)
		}
		s.holds(t, "a.txt", "another hand", true)
		s.holds(t, "sub/log.txt", "one\ntwo\n", true)
		s.holds(t, "b.txt", "", false)
		s.outside(t, s.Root, "a.txt", "new a")
		did(t, s.J.Recover(s.Root), s.J.Recover(s.Root))
		s.holds(t, "a.txt", "old a", true)
		s.holds(t, "b.txt", "old b", true)
		s.holds(t, "sub/log.txt", "", false)
		did(t, s.begin(t, s.Root, "second", nil).Done())
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"second:done", "first:" + model.RunRolledBack}) {
			t.Errorf("Runs = %v", got)
		}
	})
}

// failsTheChange fails the test unless err matches want, the change then
// takes neither another operation nor Done, and RollBack ends it.
func failsTheChange(t *testing.T, c port.FileChange, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("the operation = %v, want %v", err, want)
	}
	if c.Replace("later.txt", nil, "") == nil || c.Done() == nil {
		t.Error("a failed change took another operation or Done")
	}
	did(t, c.RollBack())
}

func fileJournalRefusals(t *testing.T, build FileJournalMaker) {
	t.Helper()
	t.Run("a Begin that is refused begins no run", func(t *testing.T) {
		s := build(t)
		for _, run := range []string{"", "a/b", "..", "a b"} {
			if _, err := s.J.Begin(s.Root, run, nil); !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("Begin(%q) = %v, want fs.ErrInvalid", run, err)
			}
		}
		if _, err := s.J.Begin(s.Root, "first", []byte("{")); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Begin with an extra that is not JSON = %v, want fs.ErrInvalid", err)
		}
		did(t, s.begin(t, s.Root, "first", nil).Done())
		for _, run := range []string{"first", "First"} {
			if _, err := s.J.Begin(s.Root, run, nil); !errors.Is(err, fs.ErrExist) {
				t.Errorf("Begin(%q) of a run held = %v, want fs.ErrExist", run, err)
			}
		}
		if got := ids(s.runs(t)); !slices.Equal(got, []string{"first:done"}) {
			t.Errorf("Runs = %v, want the one begun", got)
		}
	})
	for _, c := range []struct {
		name  string
		holds string
		want  error
	}{
		{"another digest", digest.Hex([]byte("other")), port.ErrFileChanged},
		{"no digest", "zz", fs.ErrInvalid},
		{"a digest too long", strings.Repeat("a", 128), fs.ErrInvalid},
	} {
		t.Run("a replace under "+c.name+" fails the change and leaves the file", func(t *testing.T) {
			s := build(t)
			s.outside(t, s.Root, "a.txt", "old a")
			ch := s.begin(t, s.Root, "first", nil)
			failsTheChange(t, ch, ch.Replace("a.txt", []byte("new a"), c.holds), c.want)
			s.holds(t, "a.txt", "old a", true)
		})
	}
	t.Run("a replace under a condition makes no file", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		failsTheChange(t, c, c.Replace("a.txt", []byte("new a"), digest.Hex(nil)), port.ErrFileChanged)
		s.holds(t, "a.txt", "", false)
	})
	t.Run("a remove of a file that is not there fails the change", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		failsTheChange(t, c, c.Remove("a.txt"), fs.ErrNotExist)
	})
	t.Run("a path that leaves the root fails the change", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		failsTheChange(t, c, c.Replace("../a.txt", nil, ""), port.ErrOutside)
	})
	t.Run("a file changed between two operations of a run is not written over", func(t *testing.T) {
		s := build(t)
		c := s.begin(t, s.Root, "first", nil)
		did(t, c.Replace("a.txt", []byte("new a"), ""))
		s.outside(t, s.Root, "a.txt", "another hand")
		if err := c.Append("a.txt", []byte("more")); !errors.Is(err, port.ErrFileChanged) {
			t.Errorf("Append = %v, want ErrFileChanged", err)
		}
		s.holds(t, "a.txt", "another hand", true)
		if err := c.RollBack(); !errors.Is(err, port.ErrFileChanged) {
			t.Errorf("RollBack = %v, want ErrFileChanged", err)
		}
	})
}
