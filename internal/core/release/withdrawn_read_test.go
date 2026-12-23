package release_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const oneWithdrawn = "format: 1\nwithdrawn:\n  - release: 1.2.2\n    reason: a rule that refuses good code\n    date: 2026-11-01\n"

// tipWorld is a world whose source's default branch holds the file at p.
func tipWorld(t *testing.T, p, c string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.CommitTip(source, p, c)
	return w
}

func readWithdrawn(t *testing.T, w *porttest.World, kept ...string) (release.WithdrawnRead, error) {
	t.Helper()
	return release.ReadWithdrawn(t.Context(), w.Ports().Medium, source, model.WithdrawnList{Releases: kept})
}

// TestTheWithdrawnListIsReadAtTheSourcesTip: the list at the tip is read
// with the commit it was read at, live, and a tip with no list has none
// withdrawn. Planted failure: the commit not named, or no list read as an
// error.
func TestTheWithdrawnListIsReadAtTheSourcesTip(t *testing.T) {
	t.Parallel()
	got, err := readWithdrawn(t, tipWorld(t, release.WithdrawnPath, oneWithdrawn))
	if err != nil || got.Cached || got.Commit == "" || !slices.Equal(release.Releases(got.List), []string{"1.2.2"}) {
		t.Errorf("ReadWithdrawn = %+v, %v; want 1.2.2 withdrawn, live, as of a commit", got, err)
	}
	got, err = readWithdrawn(t, tipWorld(t, "README.md", "a rulebook\n"))
	if err != nil || got.Cached || got.Commit != "" || len(got.List.Entries) != 0 {
		t.Errorf("ReadWithdrawn of a tip with no list = %+v, %v; want none withdrawn", got, err)
	}
}

// TestAWithdrawnListFromAnUnreachableSourceIsTheKeptTips: a source that
// cannot be reached answers the list at the tip the cache kept, marked
// cached, and with no tip kept it is not fetched. Planted failure: Cached
// dropped, or a source never reached read as none withdrawn.
func TestAWithdrawnListFromAnUnreachableSourceIsTheKeptTips(t *testing.T) {
	t.Parallel()
	w := tipWorld(t, release.WithdrawnPath, oneWithdrawn)
	live, err := readWithdrawn(t, w)
	if err != nil {
		t.Fatalf("ReadWithdrawn = %v; want it read", err)
	}
	w.Unreachable(source)
	got, err := readWithdrawn(t, w, "1.2.2")
	if err != nil || !got.Cached || got.Commit != live.Commit || len(got.List.Entries) != 1 {
		t.Errorf("ReadWithdrawn offline = %+v, %v; want the kept tip's list, cached, as of %s", got, err, live.Commit)
	}
	never := tipWorld(t, release.WithdrawnPath, oneWithdrawn)
	never.Unreachable(source)
	if got, err := readWithdrawn(t, never); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("ReadWithdrawn of a source never reached = %+v, %v; want port.ErrNotFetched", got, err)
	}
}

// TestAKeptTipWithNoListIsCached: a source out of reach whose kept tip holds
// no list, as every rulebook's does before its first withdrawal, has none
// withdrawn, marked cached and as of the kept commit, so it is as old as the
// last fetch that reached the source. Planted failure: the cached marker
// dropped for a tip with no list, which reads a blocked fetch as a live one.
func TestAKeptTipWithNoListIsCached(t *testing.T) {
	t.Parallel()
	w := tipWorld(t, "README.md", "a rulebook\n")
	if _, err := readWithdrawn(t, w); err != nil {
		t.Fatalf("ReadWithdrawn = %v; want a tip with no list read", err)
	}
	w.Unreachable(source)
	got, err := readWithdrawn(t, w)
	if err != nil || !got.Cached || got.Commit == "" || len(got.List.Entries) != 0 {
		t.Errorf("ReadWithdrawn offline of a kept tip with no list = %+v, %v; want none withdrawn, cached, as of the kept commit", got, err)
	}
}

// TestAWithdrawnListThatDropsAKeptReleaseIsRefused: a list that no longer
// withdraws a release this machine read withdrawn, and a list that is gone,
// are refused rewritten; one that adds a release is taken; one that breaks
// its format is refused malformed. Planted failure: StillWithdraws taken out
// of ReadWithdrawn.
func TestAWithdrawnListThatDropsAKeptReleaseIsRefused(t *testing.T) {
	t.Parallel()
	for name, w := range map[string]*porttest.World{
		"dropped": tipWorld(t, release.WithdrawnPath, "format: 1\nwithdrawn: []\n"),
		"gone":    tipWorld(t, "README.md", "a rulebook\n"),
	} {
		got, err := readWithdrawn(t, w, "1.2.2")
		if r, ok := errors.AsType[*release.Refused](err); !ok || r.Cause != release.WithdrawnRewritten {
			t.Errorf("%s: ReadWithdrawn = %+v, %v; want refused %s", name, got, err, release.WithdrawnRewritten)
		}
	}
	added := oneWithdrawn + "  - release: 1.3.0\n    reason: another\n    date: 2026-11-02\n"
	if got, err := readWithdrawn(t, tipWorld(t, release.WithdrawnPath, added), "1.2.2"); err != nil || len(got.List.Entries) != 2 {
		t.Errorf("ReadWithdrawn of a list grown = %+v, %v; want both read", got, err)
	}
	got, err := readWithdrawn(t, tipWorld(t, release.WithdrawnPath, "format: 1\nwithdrawn: {}\n"))
	if r, ok := errors.AsType[*release.Refused](err); !ok || r.Cause != release.WithdrawnMalformed {
		t.Errorf("ReadWithdrawn of a broken list = %+v, %v; want refused %s", got, err, release.WithdrawnMalformed)
	}
}

// TestAWithdrawnListThatDropsAKeptArchiveIsRefused: a list that no longer
// names the archive this machine's last read of it named, or names another
// successor or day, is refused rewritten, since an archive is never taken
// back; the same archive, or one where none was kept, is taken.
// Planted failure: StillArchived taken out of ReadWithdrawn.
func TestAWithdrawnListThatDropsAKeptArchiveIsRefused(t *testing.T) {
	t.Parallel()
	kept := &model.StateArchive{Successor: "https://example.com/next.git", Date: "2026-11-10"}
	archived := func(successor, date string) string {
		return oneWithdrawn + "archived:\n  successor: \"" + successor + "\"\n  date: " + date + "\n"
	}
	for _, c := range []struct {
		name, list string
		kept       *model.StateArchive
		refused    bool
	}{
		{name: "the same archive", list: archived(kept.Successor, kept.Date), kept: kept},
		{name: "an archive first named", list: archived(kept.Successor, kept.Date)},
		{name: "the archive dropped", list: oneWithdrawn, kept: kept, refused: true},
		{name: "another successor", list: archived("https://example.com/other.git", kept.Date), kept: kept, refused: true},
		{name: "another day", list: archived(kept.Successor, "2026-11-11"), kept: kept, refused: true},
		{name: "the list gone", list: "", kept: kept, refused: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, keptList := tipWorld(t, "README.md", "a rulebook\n"), model.WithdrawnList{Archived: c.kept}
			if c.list != "" {
				w = tipWorld(t, release.WithdrawnPath, c.list)
				keptList.Releases = []string{"1.2.2"}
			}
			got, err := release.ReadWithdrawn(t.Context(), w.Ports().Medium, source, keptList)
			r, refused := errors.AsType[*release.Refused](err)
			if refused != c.refused || refused && r.Cause != release.WithdrawnRewritten || !refused && err != nil {
				t.Fatalf("ReadWithdrawn = %+v, %v; want refused %s: %v", got, err, release.WithdrawnRewritten, c.refused)
			}
			if !c.refused && (got.List.Archived == nil || release.StateArchive(got.List) == nil || *release.StateArchive(got.List) != *kept) {
				t.Errorf("archive read = %+v, want %+v kept", got.List.Archived, kept)
			}
		})
	}
}

// TestARefusalIsMaskedBeforeItIsQuoted: Masked lays the mask on each
// word as it was read, not as the sentence shows it, and says it cannot for a
// refusal that carries the parser's own text or a word already cut.
//
// Risk: a private name behind an escaped character, or cut short, is said.
// Planted: the refusal keeps the quoted word; an error's text is masked as a
// word is.
func TestARefusalIsMaskedBeforeItIsQuoted(t *testing.T) {
	t.Parallel()
	read := "\u202e" + strings.Repeat("a", 80) + " zorbquux"
	mask := func(s string) string {
		if s == read {
			return "<name>"
		}
		return s
	}
	refused := func(err error) *release.Refused {
		t.Helper()
		r, ok := errors.AsType[*release.Refused](err)
		if !ok {
			t.Fatalf("err = %v, want a refusal", err)
		}
		return r
	}
	_, unknownKey := release.ParseWithdrawn([]byte(oneWithdrawn + "\"" + read + "\": 1\n"))
	kept := &model.StateArchive{Successor: read, Date: "2026-11-10"}
	for name, err := range map[string]error{"a key": unknownKey, "a kept archive": release.StillArchived(kept, release.Withdrawn{})} {
		r := refused(err)
		want := strings.Replace(r.Msg, release.Shown(read), `"<name>"`, 1)
		if got, ok := r.Masked(mask); !ok || got != want || want == r.Msg {
			t.Errorf("%s: masked = %q, %v, want %q", name, got, ok, want)
		}
	}
	hash := func(h string) *release.Refused {
		return refused(release.WantForm(release.Want{Source: source, Version: "1.2.3", ContentHash: h}))
	}
	if got, ok := hash("zorbquux").Masked(strings.ToUpper); !ok || !strings.Contains(got, `is "ZORBQUUX"`) {
		t.Errorf("a hash in no form: masked = %q, %v", got, ok)
	}
	_, twice := release.ParseWithdrawn([]byte(oneWithdrawn + "format: 1\n"))
	if got, ok := refused(twice).Masked(strings.ToUpper); !ok || !strings.Contains(got, "the key FORMAT is written again") {
		t.Errorf("a key written again: masked = %q, %v", got, ok)
	}
	listed := strings.NewReplacer("zorbquux", "<name>", "4711", "<name>").Replace
	for data, want := range map[string]string{
		"format: &zorbquux 1\n":             "the anchor &<name> lets",
		"4711: 1\n":                         "a mapping key must be a string, got <name>",
		"format: &bob:zq@example.com/x 1\n": "the anchor &bob lets",
	} {
		_, err := release.ParseWithdrawn([]byte(data))
		if got, ok := refused(err).Masked(listed); !ok || !strings.Contains(got, want) || strings.Contains(got, "zq") {
			t.Errorf("%q: masked = %q, %v, want %q", data, got, ok, want)
		}
	}
	long := hash(strings.Repeat("a", 72) + " zorbquux")
	if got, ok := long.Masked(listed); !ok || !strings.Contains(got, ` <name>"`) {
		t.Errorf("a hash masked, then cut: masked = %q, %v", got, ok)
	}
	_, unread := release.ParseWithdrawn([]byte("format: [\n"))
	for name, r := range map[string]*release.Refused{
		"the parser's text": refused(unread),
		"one made whole":    {Cause: release.WithdrawnMalformed, Msg: "zorbquux"},
	} {
		if got, ok := r.Masked(mask); ok || got != "" {
			t.Errorf("%s: masked = %q, %v, want none", name, got, ok)
		}
	}
}
