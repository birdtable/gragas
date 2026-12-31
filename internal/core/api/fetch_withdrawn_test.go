package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	bookFrom  = "https://example.com/book.git"
	fetchRepo = "/w/project"
	pinFile   = ".gragas/pin.json"
	listOf100 = "format: 1\nwithdrawn:\n  - release: 1.0.0\n    reason: a rule that refuses good code\n    date: 2026-11-20\n"
)

// bookFiles are the files of the release v1.0.0 the fetch tests seed.
func bookFiles() map[string]string {
	return map[string]string{"parts.yaml": "layers: []\n", "rulebook.json": rulebookLine("")}
}

// rulebookLine is a release's rulebook.json, more written into it.
func rulebookLine(more string) string {
	return `{"contract":3,"name":"book","version":"1.0.0","language":"en","kind":"organisation"` + more + "}\n"
}

// pinnedWorld is a project pinned to release 1.0.0 of bookFrom at its sum,
// whose source's default branch holds list as its withdrawn list, or none
// when list is "".
func pinnedWorld(t *testing.T, list string) *porttest.World {
	t.Helper()
	return withdrawnWorld(t, bookFiles(), "", list)
}

// withdrawnWorld is pinnedWorld with the release's files, and mark written into
// the pin.
func withdrawnWorld(t *testing.T, files map[string]string, mark, list string) *porttest.World {
	t.Helper()
	scratch := porttest.NewWorld(t)
	scratch.SeedRelease(bookFrom, "v1.0.0", files)
	r := scratch.Ports().Remote
	book, err := releasedRoot(t.Context(), scratch.Ports().Medium, bookFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	w := porttest.NewWorld(t)
	w.SeedRelease(bookFrom, "v1.0.0", files)
	w.Seed(releasesCache, nil)
	w.Seed(fetchRepo, map[string]string{
		".git":              "gitdir: elsewhere\n",
		pinFile:             strings.Replace(onePin(`"name":"book","source":"`+bookFrom+`","version":"1.0.0"`, `"part:base"`), "{", "{"+mark, 1),
		".gragas/lock.json": lockJSON("book", "1.0.0", digest.Prefixed(nil), "", sum),
	})
	if list == "" {
		w.CommitTip(bookFrom, "README.md", "a rulebook\n")
	} else {
		w.CommitTip(bookFrom, "withdrawn.json", jsonLine(list))
	}
	return w
}

func fetchOn(t *testing.T, w *porttest.World, day string) (model.Fetch, error) {
	t.Helper()
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return day }, WithdrawnDays: 7,
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
	return coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, ask)
}

func stateIn(t *testing.T, w *porttest.World) string {
	t.Helper()
	s, _ := w.File(model.Root(fetchRepo), stateFile)
	return s
}

// TestFetchReadsTheWithdrawnListAndKeepsItInTheStateFile: fetch --apply
// reads the list at the tip of the release's source, says the commit and
// that it withdraws the pinned release, and keeps today and the releases it
// withdraws in the state file; a tip with no list keeps today and none.
// Planted failure: the state file not written, or the pin's withdrawal not
// named.
func TestFetchReadsTheWithdrawnListAndKeepsItInTheStateFile(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100)
	got, err := fetchOn(t, w, "2026-11-22")
	if err != nil || got.Withdrawn == nil {
		t.Fatalf("FetchAt = %+v, %v; want the list read", got, err)
	}
	wd := *got.Withdrawn
	if wd.Commit == "" || wd.Cached || wd.LastFetch != "2026-11-22" || wd.NotChecked != "" ||
		wd.Release == nil || wd.Release.Date != "2026-11-20" || wd.Release.Reason != "a rule that refuses good code" {
		t.Errorf("FetchAt withdrawn = %+v; want 1.0.0 withdrawn, read live today", wd)
	}
	if s := stateIn(t, w); !strings.Contains(s, "2026-11-22") || !strings.Contains(s, `"1.0.0"`) {
		t.Errorf("state file = %q; want today's fetch and 1.0.0 withdrawn", s)
	}
	none := pinnedWorld(t, "")
	got, err = fetchOn(t, none, "2026-11-22")
	if err != nil || got.Withdrawn == nil || got.Withdrawn.Commit != "" || got.Withdrawn.Release != nil {
		t.Fatalf("FetchAt of a tip with no list = %+v, %v; want none withdrawn", got, err)
	}
	if s := stateIn(t, none); !strings.Contains(s, "2026-11-22") || strings.Contains(s, "1.0.0") {
		t.Errorf("state file = %q; want today's fetch and none withdrawn", s)
	}
}

// TestFetchRefusesAListThatTakesBackAWithdrawalItKept: once the state file
// keeps 1.0.0 withdrawn, a list at the tip that no longer withdraws it ends
// refused, naming fetch again, and the state file is left as it was.
// Planted failure: the state file's releases not handed to the read.
func TestFetchRefusesAListThatTakesBackAWithdrawalItKept(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100)
	if _, err := fetchOn(t, w, "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	kept := stateIn(t, w)
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine("format: 1\nwithdrawn: []\n"))
	_, err := fetchOn(t, w, "2026-11-23")
	r, ok := coreapi.AsRefusal(err)
	if !ok || r.Word() != model.Refused || r.Hint() != "gragas fetch --apply" || !strings.Contains(r.Observed(), "no longer withdraws 1.0.0") {
		t.Fatalf("FetchAt of a list rewritten = %v; want refused, naming 1.0.0", err)
	}
	if s := stateIn(t, w); s != kept {
		t.Errorf("state file = %q; want it left as %q", s, kept)
	}
}

// TestAKeptTipWithNoListIsAsOldAsTheLastFetch: a source out of reach whose
// kept tip holds no list is a cached read like one that holds a list: it
// keeps the state file's last fetch, says how old it is, and past
// withdrawn-age does not speak for this machine. Planted failure: a kept tip
// with no list read as live, which makes every blocked fetch the last fetch,
// so a rulebook's first withdrawal is never seen and never said unchecked.
func TestAKeptTipWithNoListIsAsOldAsTheLastFetch(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, "")
	if _, err := fetchOn(t, w, "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	w.Unreachable(bookFrom)
	got, err := fetchOn(t, w, "2026-11-25")
	if err != nil || got.Withdrawn == nil {
		t.Fatalf("FetchAt offline = %+v, %v; want the kept tip read", got, err)
	}
	if wd := *got.Withdrawn; !wd.Cached || wd.Commit == "" || wd.LastFetch != "2026-11-22" || wd.Days != 3 || wd.NotChecked != "" || wd.Release != nil {
		t.Errorf("FetchAt offline = %+v; want the kept tip, cached, 3 days old", wd)
	}
	if s := stateIn(t, w); !strings.Contains(s, "2026-11-22") || strings.Contains(s, "2026-11-25") {
		t.Errorf("state file = %q; want the last fetch that reached the source kept", s)
	}
	got, err = fetchOn(t, w, "2026-12-01")
	want := "withdrawn: not checked on this machine: the last fetch, 2026-11-22, is older than 7 days"
	if err != nil || got.Withdrawn == nil || !got.Withdrawn.Cached || got.Withdrawn.NotChecked != want {
		t.Errorf("FetchAt offline past the age = %+v, %v; want %q", got.Withdrawn, err, want)
	}
}

// TestACachedWithdrawnListSaysHowOldItIs: a source out of reach answers the
// list at the tip the cache kept, as of its commit, as old as the last fetch
// that reached it, which the state file keeps; past withdrawn-age it does not
// speak for this machine; a source never reached is not checked and writes
// nothing. Planted failure: a cached read made the last fetch, or the age not
// held to withdrawn-age.
func TestACachedWithdrawnListSaysHowOldItIs(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100)
	live, err := fetchOn(t, w, "2026-11-22")
	if err != nil {
		t.Fatal(err)
	}
	w.Unreachable(bookFrom)
	got, err := fetchOn(t, w, "2026-11-25")
	if err != nil || got.Withdrawn == nil {
		t.Fatalf("FetchAt offline = %+v, %v; want the cached list", got, err)
	}
	if wd := *got.Withdrawn; !wd.Cached || wd.Commit != live.Withdrawn.Commit || wd.LastFetch != "2026-11-22" || wd.Days != 3 || wd.NotChecked != "" || wd.Release == nil {
		t.Errorf("FetchAt offline = %+v; want the kept list, 3 days old, still speaking", wd)
	}
	if s := stateIn(t, w); !strings.Contains(s, "2026-11-22") {
		t.Errorf("state file = %q; want the last fetch that reached the source kept", s)
	}
	got, err = fetchOn(t, w, "2026-12-01")
	want := "withdrawn: not checked on this machine: the last fetch, 2026-11-22, is older than 7 days"
	if err != nil || got.Withdrawn == nil || got.Withdrawn.Days != 9 || got.Withdrawn.NotChecked != want {
		t.Errorf("FetchAt offline past the age = %+v, %v; want %q", got.Withdrawn, err, want)
	}
	never := pinnedWorld(t, listOf100)
	never.Unreachable(bookFrom)
	got, err = fetchOn(t, never, "2026-11-22")
	if err != nil || got.Withdrawn == nil || !strings.HasPrefix(got.Withdrawn.NotChecked, "withdrawn: not checked on this machine: ") || got.Withdrawn.Commit != "" {
		t.Errorf("FetchAt of a source never reached = %+v, %v; want not checked", got.Withdrawn, err)
	}
	if s := stateIn(t, never); s != "" {
		t.Errorf("state file = %q; want none written", s)
	}
}

// TestFetchKeepsTheArchiveAndRefusesAListThatTakesItBack: a list that says
// the rulebook is archived has its archive kept in the state file with the
// releases; once kept, a list at the tip that no longer names it ends refused,
// naming fetch again, and the state file is left as it was.
// Planted failure: the archive not handed to the state file, or the kept
// archive not handed to the read.
func TestFetchKeepsTheArchiveAndRefusesAListThatTakesItBack(t *testing.T) {
	t.Parallel()
	w := pinnedWorld(t, listOf100+"archived:\n  successor: https://example.com/next.git\n  date: 2026-11-21\n")
	if _, err := fetchOn(t, w, "2026-11-22"); err != nil {
		t.Fatal(err)
	}
	kept := stateIn(t, w)
	if !strings.Contains(kept, `"archived":{"date":"2026-11-21","successor":"https://example.com/next.git"}`) {
		t.Fatalf("state file = %q; want the archive kept", kept)
	}
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf100))
	_, err := fetchOn(t, w, "2026-11-23")
	r, ok := coreapi.AsRefusal(err)
	if !ok || r.Word() != model.Refused || r.Hint() != "gragas fetch --apply" || !strings.Contains(r.Observed(), "an archive is never taken back") {
		t.Fatalf("FetchAt of a list that drops its archive = %v; want refused, naming the archive", err)
	}
	if s := stateIn(t, w); s != kept {
		t.Errorf("state file = %q; want it left as %q", s, kept)
	}
}

// TestFetchRefusesAnArchiveTheStateFileCouldNotKeep: a list whose archive
// names no real day, or a successor that is blank, is refused malformed, and
// the state file is left as it was and still reads, so the next fetch of a
// mended list goes on. Risk: the source's tip writes into the state file an
// archive its reader refuses, which locks every later run out of the file.
// Planted failure: archivedOf's real day, or its trimmed successor, taken out.
func TestFetchRefusesAnArchiveTheStateFileCouldNotKeep(t *testing.T) {
	t.Parallel()
	for name, archive := range map[string]string{
		"no real day":       "archived:\n  successor: https://example.com/next.git\n  date: 2026-02-30\n",
		"a blank successor": "archived:\n  successor: \"  \"\n  date: 2026-11-21\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := pinnedWorld(t, listOf100)
			if _, err := fetchOn(t, w, "2026-11-22"); err != nil {
				t.Fatal(err)
			}
			kept := stateIn(t, w)
			w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf100+archive))
			_, err := fetchOn(t, w, "2026-11-23")
			if r, ok := coreapi.AsRefusal(err); !ok || r.Word() != model.Refused || !strings.Contains(r.Observed(), "a real day") {
				t.Fatalf("FetchAt of a list whose archive the state file could not keep = %v; want refused malformed", err)
			}
			if s := stateIn(t, w); s != kept {
				t.Errorf("state file = %q; want it left as %q", s, kept)
			}
			if _, err := project.ParseState(stateFile, []byte(stateIn(t, w))); err != nil {
				t.Errorf("state file no longer reads: %v", err)
			}
			w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf100))
			if _, err := fetchOn(t, w, "2026-11-24"); err != nil {
				t.Errorf("FetchAt of the list mended = %v; want it read", err)
			}
		})
	}
}
