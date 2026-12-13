package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// The journal's runs are made by this engine, but read back from a folder a
// person, a crash or another version may have changed, so what reads them is
// a parser of input the program did not write (tests.generated.1).

// journalOfDetails is a world whose journal answers one run r1, ended done,
// with extra as its extra bytes and one kept file named kept, whose digests
// before and after are the given ones.
func journalOfDetails(t *testing.T, extra []byte, kept, before, after string) *journalWorld {
	t.Helper()
	j := newJournalWorld(t, map[string]string{"a.txt": "new"})
	j.w.Seed("/state/c", map[string]string{"copy": "old"})
	j.ports.FileJournal = canned{j.ports.FileJournal, []model.FileRun{{
		ID: "r1", Outcome: "done", Began: now - 300, Extra: extra,
		Kept: []model.FileKept{{Path: kept, At: "/state/c/copy", Existed: true, Before: before, After: after}},
	}}}
	return j
}

// The seeds of the details: the shapes the engine writes, and the same
// shapes wrong in each field, each named by what it holds.
func detailSeeds() []struct {
	claim, extra        string
	kept, before, after string
} {
	old, now := digest.Hex([]byte("old")), digest.Hex([]byte("new"))
	return []struct {
		claim, extra        string
		kept, before, after string
	}{
		{"what the engine writes", `{"command":"gragas test","plan":"sha256:p"}`, "a.txt", old, now},
		{"a file the run made", `{"command":"gragas test"}`, "a.txt", "", now},
		{"a command that is no text and a path outside", `{"command":7}`, "../a.txt", old, ""},
		{"no extra and digests that are no digests", ``, "", "zz", "zz"},
		{"an extra that is no object, kept in the clone's own folder", `[]`, ".git/config", old, now},
		{"a null extra, a file the run left as it was", `null`, "a.txt", now, now},
		{"a key twice and a run id that is no text", `{"command":"a","command":"b","recovered":[1]}`, "a.txt", old, now},
	}
}

// FuzzJournalDetails (tests.generated.1): whatever the extra of a run and the
// fields of a kept file are, listing the runs does not panic and names the
// run once with a state, and restoring it, which only reads, does not panic
// and answers files and lines that pair up, or an error.
func FuzzJournalDetails(f *testing.F) {
	for _, s := range detailSeeds() {
		f.Add([]byte(s.extra), s.kept, s.before, s.after)
	}
	f.Fuzz(func(t *testing.T, extra []byte, kept, before, after string) {
		j := journalOfDetails(t, extra, kept, before, after)
		list, err := coreapi.JournalList(t.Context(), readOnly(t, j.ports), j.root)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(list.Runs) != 1 || list.Runs[0].Run != "r1" || list.Runs[0].State == "" || list.Runs[0].State == "open" {
			t.Fatalf("list = %+v, want r1 closed with a state", list.Runs)
		}
		got, err := coreapi.JournalRestore(t.Context(), readOnly(t, j.ports), j.root, restoreAsk("r1"), posix)
		if err != nil {
			return
		}
		if len(got.Files) != len(got.Lines) {
			t.Fatalf("restore: %d files and %d lines: %+v", len(got.Files), len(got.Lines), got)
		}
		if (len(got.Moved) > 0 || len(got.Damaged) > 0) && len(got.Lines) > 0 {
			t.Fatalf("restore refused and still gave lines: %+v", got)
		}
	})
}

// TestTheJournalDetailSeedsReachTheReaders is the anti-vacuity check of
// FuzzJournalDetails: the first seed, which is what the engine writes, lists
// its file and its command; the same seed with the kept path changed lists
// that file instead; and an extra that is no JSON still lists the run, with
// no command. So the details are read, not skipped.
func TestTheJournalDetailSeedsReachTheReaders(t *testing.T) {
	t.Parallel()
	s := detailSeeds()[0]
	j := journalOfDetails(t, []byte(s.extra), s.kept, s.before, s.after)
	list, err := coreapi.JournalList(t.Context(), readOnly(t, j.ports), j.root)
	if err != nil || len(list.Runs) != 1 || list.Runs[0].State != "done" || list.Runs[0].Command != "gragas test" ||
		len(list.Runs[0].Files) != 1 || list.Runs[0].Files[0] != "a.txt" {
		t.Fatalf("the seed lists %+v, %v; want r1 done with its command and a.txt", list.Runs, err)
	}
	other := journalOfDetails(t, []byte(s.extra), "b.txt", s.before, s.after)
	if l, err := coreapi.JournalList(t.Context(), readOnly(t, other.ports), other.root); err != nil || len(l.Runs[0].Files) != 1 || l.Runs[0].Files[0] != "b.txt" {
		t.Fatalf("the changed path lists %+v, %v; want b.txt", l.Runs, err)
	}
	bad := journalOfDetails(t, []byte(`{"command":7`), s.kept, s.before, s.after)
	if l, err := coreapi.JournalList(t.Context(), readOnly(t, bad.ports), bad.root); err != nil || l.Runs[0].State != "done" || l.Runs[0].Command != "" {
		t.Fatalf("an extra cut short lists %+v, %v; want r1 done with no command", l.Runs, err)
	}
}
